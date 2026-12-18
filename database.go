package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Database manager for MariaDB and MySQL. Every request is SQL that Go
// builds or checks, sent base64-encoded on stdin to the server's own client
// in --binary-mode (no client commands such as \! or source) and read back
// as --xml, which marks NULL apart from the text "NULL".

const (
	dbOutputLimit = 8 << 20
	dbCellLimit   = 64 << 10
	dbRowLimit    = 1000
	dbPageRows    = 100
	dbDoneMarker  = "__blupanel_done_"
)

// dbScript opens the client, falling back to Debian's maintenance account
// for root, and limits each statement to 25 seconds on either server.
const dbScript = `c=$(command -v mariadb || command -v mysql) || { echo 'BLUDB NOCLIENT'; exit 0; }
set -- --binary-mode --local-infile=0
if v=$("$c" "$@" -N -B -e 'SELECT VERSION()' 2>/dev/null); then :
elif [ "$(id -u)" = 0 ] && [ -r /etc/mysql/debian.cnf ] && v=$("$c" --defaults-file=/etc/mysql/debian.cnf "$@" -N -B -e 'SELECT VERSION()' 2>/dev/null); then
  set -- --defaults-file=/etc/mysql/debian.cnf "$@"
else "$c" "$@" -N -B -e 'SELECT 1' >/dev/null; echo 'BLUDB FAIL'; exit 0; fi
echo "BLUDB VERSION $v"
%s
case "$v" in *MariaDB*) limit='SET SESSION max_statement_time=25;';; *) limit='SET SESSION max_execution_time=25000;';; esac
{ printf '%%s\n' "$limit"; base64 -d <<'BLUSQL'
%s
BLUSQL
} | "$c" "$@" --xml --default-character-set=utf8mb4 | head -c %d
`

// BluHost records which customer owns each database and MariaDB account.
const dbOwnerScript = `db=%s
if [ -r "$db" ]; then
  owners="SELECT 'OWNER '||d.db_name||' '||u.username FROM databases_ d JOIN users u ON u.id=coalesce(d.owner_user_id,(SELECT owner_user_id FROM sites WHERE id=d.site_id)) UNION ALL SELECT 'ACCOUNT '||a.mysql_user||' '||u.username FROM db_accounts a JOIN users u ON u.id=a.user_id"
  old="SELECT 'OWNER '||d.db_name||' '||u.username FROM databases_ d JOIN sites s ON s.id=d.site_id JOIN users u ON u.id=s.owner_user_id"
  if command -v sqlite3 >/dev/null; then
    rows=$(sqlite3 -batch -init /dev/null -readonly "$db" "$owners" 2>/dev/null || sqlite3 -batch -init /dev/null -readonly "$db" "$old" 2>/dev/null)
  elif command -v python3 >/dev/null; then
    rows=$(python3 -I -B -c 'import sys,sqlite3
db=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True,timeout=2)
for q in sys.argv[2:]:
  try:
    for row in db.execute(q): print(row[0])
    break
  except sqlite3.Error: pass' "$db" "$owners" "$old" 2>/dev/null)
  fi
  echo 'BLUDB PANEL'
  printf '%%s\n' "$rows" | head -n 20000 | sed -n 's/^\(OWNER\|ACCOUNT\) /BLUDB &/p'
fi`

type DBResult struct {
	Columns   []string
	Rows      [][]*string // nil is SQL NULL
	Truncated bool        // more rows than shown
}

type DBStatement struct {
	SQL      string
	Results  []DBResult
	Affected int64 // rows changed by INSERT, UPDATE, DELETE or REPLACE; -1 otherwise
	Done     bool
}

type DBReply struct {
	Version    string
	Statements []DBStatement
	Error      string
	Failed     int  // index of the statement that failed, -1 when none
	Partial    bool // output passed the size limit
	Elapsed    int64
}

type DBQuery struct {
	Sudo          bool
	Database, SQL string
	Write         bool
}

type DBDatabase struct {
	Name, Charset, Owner string
	Tables               int
	Size                 int64
	System               bool
}

type DBAccount struct{ User, Host, Owner string }

type DBOverview struct {
	Version   string
	Databases []DBDatabase
	Accounts  []DBAccount
	Panel     bool
	Error     string
}

type DBTableQuery struct {
	Sudo            bool
	Database, Table string
	Offset          int
	Order           string
	Desc            bool
}

type DBTableView struct {
	Columns, Indexes, Rows DBResult
	Create                 string
	More                   bool
	Error                  string
}

func sqlIdent(s string) (string, error) {
	if s == "" || utf8.RuneCountInString(s) > 64 || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00") || strings.TrimRight(s, " ") != s {
		return "", errors.New("ชื่อฐานข้อมูลหรือตารางไม่ถูกต้อง")
	}
	return "`" + strings.ReplaceAll(s, "`", "``") + "`", nil
}

// sqlText is a string literal that means the same under every sql_mode.
func sqlText(s string) string {
	if s == "" {
		return "''"
	}
	return "CONVERT(0x" + hex.EncodeToString([]byte(s)) + " USING utf8mb4)"
}

type sqlPart struct {
	text, bare string // bare: comments and quoted text blanked
}

// splitSQL splits on semicolons outside quotes and comments.
func splitSQL(sql string) ([]sqlPart, error) {
	var parts []sqlPart
	var text, bare strings.Builder
	flush := func() {
		if t := strings.TrimSpace(text.String()); t != "" {
			parts = append(parts, sqlPart{t, strings.TrimSpace(bare.String())})
		}
		text.Reset()
		bare.Reset()
	}
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == ';':
			flush()
			i++
			continue
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for ; j < len(sql); j++ {
				if sql[j] == '\\' && c != '`' {
					j++
					continue
				}
				if sql[j] == c {
					if j+1 < len(sql) && sql[j+1] == c {
						j++
						continue
					}
					break
				}
			}
			if j >= len(sql) {
				return nil, errors.New("มีเครื่องหมายคำพูดที่ยังไม่ปิด")
			}
			text.WriteString(sql[i : j+1])
			if c == '`' {
				bare.WriteString("`x`")
			} else {
				bare.WriteString("''")
			}
			i = j + 1
			continue
		case c == '#' || c == '-' && strings.HasPrefix(sql[i:], "--") && (i+2 == len(sql) || sql[i+2] <= ' '):
			j := strings.IndexByte(sql[i:], '\n')
			if j < 0 {
				j = len(sql) - i
			}
			text.WriteString(sql[i : i+j])
			bare.WriteByte(' ')
			i += j
			continue
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			j := strings.Index(sql[i+2:], "*/")
			if j < 0 {
				return nil, errors.New("มีคอมเมนต์ /* ที่ยังไม่ปิด")
			}
			comment := sql[i : i+j+4]
			text.WriteString(comment)
			if strings.HasPrefix(comment, "/*!") || strings.HasPrefix(comment, "/*M!") {
				bare.WriteString(" /*! ")
			} else {
				bare.WriteByte(' ')
			}
			i += j + 4
			continue
		}
		text.WriteByte(c)
		bare.WriteByte(c)
		i++
	}
	flush()
	return parts, nil
}

var (
	sqlWord     = regexp.MustCompile(`^[(\s]*([A-Za-z]+)`)
	sqlReads    = map[string]bool{"SELECT": true, "SHOW": true, "DESCRIBE": true, "DESC": true, "EXPLAIN": true, "WITH": true, "HELP": true, "USE": true, "VALUES": true, "TABLE": true}
	sqlChanges  = map[string]bool{"INSERT": true, "UPDATE": true, "DELETE": true, "REPLACE": true}
	sqlIntoFile = regexp.MustCompile(`(?i)\bINTO\s+(OUT|DUMP)FILE\b`)
)

func firstWord(bare string) string {
	m := sqlWord.FindStringSubmatch(bare)
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1])
}

// buildQuery checks the console's SQL and adds a marker after each
// statement, so the reply tells which statements ran and how many rows changed.
func buildQuery(q DBQuery) (string, []string, error) {
	if len(q.SQL) > 256<<10 {
		return "", nil, errors.New("SQL ยาวเกิน 256 KiB ใช้การนำเข้าไฟล์แทน")
	}
	parts, err := splitSQL(q.SQL)
	if err != nil {
		return "", nil, err
	}
	if len(parts) == 0 {
		return "", nil, errors.New("ยังไม่มีคำสั่ง SQL")
	}
	if len(parts) > 50 {
		return "", nil, errors.New("เรียกได้ครั้งละไม่เกิน 50 คำสั่ง")
	}
	var b strings.Builder
	if q.Write {
		b.WriteString("SET SESSION sql_safe_updates=1;\n")
	} else {
		b.WriteString("SET SESSION TRANSACTION READ ONLY;\n")
	}
	fmt.Fprintf(&b, "SET SESSION sql_select_limit=%d;\n", dbRowLimit+1)
	if q.Database != "" {
		name, err := sqlIdent(q.Database)
		if err != nil {
			return "", nil, err
		}
		b.WriteString("USE " + name + ";\n")
	}
	statements := make([]string, len(parts))
	for i, p := range parts {
		word := firstWord(p.bare)
		if word == "DELIMITER" {
			return "", nil, errors.New("ไม่รองรับ DELIMITER สร้าง Procedure หรือ Trigger ใน Terminal")
		}
		if !q.Write && (!sqlReads[word] || strings.Contains(p.bare, "/*!") || sqlIntoFile.MatchString(p.bare)) {
			return "", nil, fmt.Errorf("คำสั่งที่ %d (%s) อาจแก้ไขข้อมูล ติ๊ก \"อนุญาตให้แก้ไข\" ก่อนเรียก", i+1, strings.ToUpper(cleanLine(word)))
		}
		statements[i] = p.text
		b.WriteString(p.text)
		// The marker reports ROW_COUNT() of the statement just before it.
		// A newline first: the statement may end in a -- or # comment.
		fmt.Fprintf(&b, "\n;\nSELECT ROW_COUNT() AS %s%d;\n", dbDoneMarker, i)
	}
	return b.String(), statements, nil
}

// cleanXML keeps the client's XML parseable: invalid UTF-8 and control
// characters in binary values become U+FFFD.
func cleanXML(data []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(data))
	for len(data) > 0 {
		r, n := utf8.DecodeRune(data)
		switch {
		case r == utf8.RuneError && n <= 1, r < 0x20 && r != '\t' && r != '\n' && r != '\r', r == 0xFFFE, r == 0xFFFF:
			b.WriteRune(utf8.RuneError)
		default:
			b.Write(data[:n])
		}
		data = data[n:]
	}
	return b.Bytes()
}

type xmlSet struct {
	marker string
	result DBResult
}

// parseDBXML reads result sets until the data ends; a cut-off stream keeps
// the complete rows before the cut.
func parseDBXML(data []byte) ([]xmlSet, bool) {
	dec := xml.NewDecoder(bytes.NewReader(cleanXML(data)))
	var sets []xmlSet
	var set *xmlSet
	var row []*string
	var cell *strings.Builder
	null := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return sets, false
		}
		if err != nil {
			return sets, true
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "resultset":
				sets = append(sets, xmlSet{result: DBResult{Columns: []string{}, Rows: [][]*string{}}})
				set = &sets[len(sets)-1]
			case "row":
				row = []*string{}
			case "field":
				if set == nil || row == nil {
					continue
				}
				cell, null = &strings.Builder{}, false
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "name":
						if len(set.result.Rows) == 0 && len(row) == len(set.result.Columns) {
							set.result.Columns = append(set.result.Columns, a.Value)
							if strings.HasPrefix(a.Value, dbDoneMarker) {
								set.marker = a.Value
							}
						}
					case "nil":
						null = a.Value == "true"
					}
				}
			}
		case xml.CharData:
			if cell != nil && cell.Len() < dbCellLimit {
				cell.Write(t[:min(len(t), dbCellLimit-cell.Len())])
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "field":
				if cell == nil {
					continue
				}
				if null {
					row = append(row, nil)
				} else {
					v := strings.ToValidUTF8(cell.String(), "\uFFFD")
					row = append(row, &v)
				}
				cell = nil
			case "row":
				if set != nil && row != nil {
					if len(set.result.Rows) < dbRowLimit {
						set.result.Rows = append(set.result.Rows, row)
					} else {
						set.result.Truncated = true
					}
				}
				row = nil
			case "resultset":
				set = nil
			}
		}
	}
}

var (
	dbLineNumber = regexp.MustCompile(` at line [0-9]+`)
	dbErrorLine  = regexp.MustCompile(`(?m)^ERROR [0-9]+.*$`)
)

// runDB sends SQL through dbScript. It returns the marker lines before the
// XML, the result sets and the client's error message, if any.
func (d *Desktop) runDB(sql string, sudo bool, prefix string) (map[string][]string, []xmlSet, bool, string, error) {
	encoded := base64.StdEncoding.EncodeToString([]byte(sql))
	var lines []string
	for len(encoded) > 76 {
		lines = append(lines, encoded[:76])
		encoded = encoded[76:]
	}
	lines = append(lines, encoded)
	script := fmt.Sprintf(dbScript, prefix, strings.Join(lines, "\n"), dbOutputLimit)
	run := d.runLog
	if dbRunner != nil {
		run = dbRunner
	}
	data, stderr, err := run(script, sudo, dbOutputLimit+(4<<20))
	if err != nil {
		return nil, nil, false, "", err
	}
	marks := map[string][]string{}
	start := bytes.Index(data, []byte("<?xml"))
	head := data
	if start >= 0 {
		head = data[:start]
	}
	for _, line := range strings.Split(string(head), "\n") {
		if rest, ok := strings.CutPrefix(line, "BLUDB "); ok {
			key, value, _ := strings.Cut(rest, " ")
			marks[key] = append(marks[key], cleanLine(value))
		}
	}
	if marks["NOCLIENT"] != nil {
		return nil, nil, false, "", errors.New("ไม่พบโปรแกรม mariadb หรือ mysql บนเครื่องนี้")
	}
	message := dbErrorLine.FindString(stderr)
	if message == "" && marks["FAIL"] != nil {
		message = firstLine(stderr)
	}
	message = cleanLine(dbLineNumber.ReplaceAllString(message, ""))
	if marks["FAIL"] != nil {
		return nil, nil, false, "", errors.New(dbHint(message))
	}
	var sets []xmlSet
	partial := false
	if start >= 0 {
		body := data[start:]
		sets, partial = parseDBXML(body)
		partial = partial || len(body) >= dbOutputLimit
	}
	return marks, sets, partial, dbHint(message), nil
}

func dbHint(message string) string {
	switch {
	case strings.Contains(message, "Access denied") && !strings.Contains(message, "command denied"):
		return message + " · เข้าฐานข้อมูลด้วย root ผ่าน unix_socket ให้ติ๊ก sudo หรือตั้ง ~/.my.cnf ของบัญชีนี้"
	case strings.Contains(message, "Can't connect"):
		return message + " · ตรวจว่า MariaDB หรือ MySQL ทำงานอยู่"
	case message == "":
		return ""
	}
	return message
}

func (d *Desktop) DBQuery(q DBQuery) (DBReply, error) {
	sql, statements, err := buildQuery(q)
	if err != nil {
		return DBReply{}, err
	}
	started := time.Now()
	marks, sets, partial, message, err := d.runDB(sql, q.Sudo, "")
	if err != nil {
		return DBReply{}, err
	}
	reply := DBReply{Statements: make([]DBStatement, len(statements)), Error: message, Failed: -1, Partial: partial, Elapsed: time.Since(started).Milliseconds()}
	if v := marks["VERSION"]; len(v) > 0 {
		reply.Version = v[0]
	}
	for i, s := range statements {
		reply.Statements[i] = DBStatement{SQL: s, Results: []DBResult{}, Affected: -1}
	}
	next, pending := 0, []DBResult{}
	for _, set := range sets {
		if set.marker == "" {
			pending = append(pending, set.result)
			continue
		}
		i, err := strconv.Atoi(strings.TrimPrefix(set.marker, dbDoneMarker))
		if err != nil || i != next || i >= len(statements) {
			continue
		}
		st := &reply.Statements[i]
		st.Results, st.Done, pending = pending, true, []DBResult{}
		if len(set.result.Rows) == 1 && len(set.result.Rows[0]) == 1 && set.result.Rows[0][0] != nil {
			n, _ := strconv.ParseInt(*set.result.Rows[0][0], 10, 64)
			if parts, _ := splitSQL(st.SQL); len(parts) == 1 && sqlChanges[firstWord(parts[0].bare)] {
				st.Affected = n
			}
		}
		next++
	}
	if next < len(statements) {
		reply.Statements[next].Results = pending
		if reply.Error != "" || partial {
			reply.Failed = next
		}
	}
	if reply.Error == "" && next < len(statements) && !partial {
		reply.Error = "คำสั่งไม่ครบ การเชื่อมต่ออาจขาดหายหรือเกินเวลา 25 วินาที"
		reply.Failed = next
	}
	return reply, nil
}

// dbRunner replaces the SSH transport in tests.
var dbRunner func(script string, sudo bool, limit int64) ([]byte, string, error)

var systemSchemas = map[string]bool{"information_schema": true, "mysql": true, "performance_schema": true, "sys": true}

func (d *Desktop) DBOverview(sudo bool) (DBOverview, error) {
	sql := fmt.Sprintf(`SET SESSION TRANSACTION READ ONLY;
SET SESSION sql_select_limit=%d;
SELECT s.SCHEMA_NAME AS name, s.DEFAULT_CHARACTER_SET_NAME AS charset, COUNT(t.TABLE_NAME) AS tables, COALESCE(SUM(t.DATA_LENGTH+t.INDEX_LENGTH),0) AS size
FROM information_schema.SCHEMATA s LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA=s.SCHEMA_NAME
GROUP BY s.SCHEMA_NAME, s.DEFAULT_CHARACTER_SET_NAME ORDER BY s.SCHEMA_NAME;
SELECT User AS user, Host AS host FROM mysql.user ORDER BY User, Host;
`, 5001)
	marks, sets, _, message, err := d.runDB(sql, sudo, fmt.Sprintf(dbOwnerScript, quote(panelDB)))
	if err != nil {
		return DBOverview{}, err
	}
	o := DBOverview{Databases: []DBDatabase{}, Accounts: []DBAccount{}, Panel: marks["PANEL"] != nil, Error: message}
	if v := marks["VERSION"]; len(v) > 0 {
		o.Version = v[0]
	}
	owners, accounts := map[string]string{}, map[string]string{}
	for _, line := range marks["OWNER"] {
		if name, user, ok := strings.Cut(line, " "); ok && siteUser.MatchString(user) {
			owners[name] = user
		}
	}
	for _, line := range marks["ACCOUNT"] {
		if name, user, ok := strings.Cut(line, " "); ok && siteUser.MatchString(user) {
			accounts[name] = user
		}
	}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	if len(sets) > 0 {
		for _, r := range sets[0].result.Rows {
			if len(r) != 4 || r[0] == nil {
				continue
			}
			tables, _ := strconv.Atoi(text(r[2]))
			size, _ := strconv.ParseInt(text(r[3]), 10, 64)
			o.Databases = append(o.Databases, DBDatabase{Name: *r[0], Charset: text(r[1]), Tables: tables, Size: size,
				Owner: owners[*r[0]], System: systemSchemas[strings.ToLower(*r[0])]})
		}
	}
	if len(sets) > 1 {
		for _, r := range sets[1].result.Rows {
			if len(r) == 2 && r[0] != nil {
				o.Accounts = append(o.Accounts, DBAccount{User: *r[0], Host: text(r[1]), Owner: accounts[*r[0]]})
			}
		}
	}
	return o, nil
}

func (d *Desktop) DBTables(sudo bool, database string) (DBReply, error) {
	if _, err := sqlIdent(database); err != nil {
		return DBReply{}, err
	}
	sql := fmt.Sprintf(`SET SESSION TRANSACTION READ ONLY;
SET SESSION sql_select_limit=%d;
SELECT TABLE_NAME AS name, TABLE_TYPE AS type, ENGINE AS engine, TABLE_ROWS AS row_estimate, DATA_LENGTH+INDEX_LENGTH AS size,
TABLE_COLLATION AS collation, UPDATE_TIME AS updated, TABLE_COMMENT AS comment
FROM information_schema.TABLES WHERE TABLE_SCHEMA=%s ORDER BY TABLE_NAME;
`, 5001, sqlText(database))
	marks, sets, partial, message, err := d.runDB(sql, sudo, "")
	if err != nil {
		return DBReply{}, err
	}
	reply := DBReply{Error: message, Failed: -1, Partial: partial, Statements: []DBStatement{{SQL: "tables", Results: []DBResult{}, Affected: -1}}}
	if v := marks["VERSION"]; len(v) > 0 {
		reply.Version = v[0]
	}
	for _, s := range sets {
		reply.Statements[0].Results = append(reply.Statements[0].Results, s.result)
		reply.Statements[0].Done = true
	}
	return reply, nil
}

var (
	dbBinary = regexp.MustCompile(`^(tinyblob|blob|mediumblob|longblob|binary|varbinary|geometry|point|linestring|polygon|multipoint|multilinestring|multipolygon|geometrycollection)$`)
	dbText   = regexp.MustCompile(`^(char|varchar|tinytext|text|mediumtext|longtext|json|enum|set)$`)
)

// rowSelect shortens long text and shows binary values as hex, so a page of
// rows stays small whatever the table holds.
func rowSelect(columns [][]*string) []string {
	var list []string
	for _, c := range columns {
		if len(c) < 3 || c[0] == nil {
			continue
		}
		name, _ := sqlIdent(*c[0])
		if name == "" {
			continue
		}
		typ := ""
		if c[2] != nil {
			typ = strings.ToLower(*c[2])
		}
		switch {
		case dbBinary.MatchString(typ):
			list = append(list, fmt.Sprintf("CONCAT('0x',HEX(SUBSTRING(%[1]s,1,48)),IF(LENGTH(%[1]s)>48,'…','')) AS %[1]s", name))
		case dbText.MatchString(typ):
			list = append(list, fmt.Sprintf("IF(CHAR_LENGTH(%[1]s)>2000,CONCAT(SUBSTRING(%[1]s,1,2000),'…'),%[1]s) AS %[1]s", name))
		case typ == "bit":
			list = append(list, fmt.Sprintf("BIN(%[1]s+0) AS %[1]s", name))
		default:
			list = append(list, name)
		}
	}
	return list
}

func (d *Desktop) DBTable(q DBTableQuery) (DBTableView, error) {
	db, err := sqlIdent(q.Database)
	if err != nil {
		return DBTableView{}, err
	}
	table, err := sqlIdent(q.Table)
	if err != nil {
		return DBTableView{}, err
	}
	if q.Offset < 0 || q.Offset > 1e9 {
		return DBTableView{}, errors.New("ตำแหน่งแถวไม่ถูกต้อง")
	}
	where := "TABLE_SCHEMA=" + sqlText(q.Database) + " AND TABLE_NAME=" + sqlText(q.Table)
	sql := `SET SESSION TRANSACTION READ ONLY;
SET SESSION sql_select_limit=5001;
SELECT COLUMN_NAME AS name, COLUMN_TYPE AS type, DATA_TYPE AS data_type, IS_NULLABLE AS nullable, COLUMN_KEY AS ` + "`key`" + `,
COLUMN_DEFAULT AS ` + "`default`" + `, EXTRA AS extra, COLUMN_COMMENT AS comment FROM information_schema.COLUMNS WHERE ` + where + ` ORDER BY ORDINAL_POSITION;
SELECT INDEX_NAME AS name, IF(NON_UNIQUE=0,'UNIQUE','') AS ` + "`unique`" + `, GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX SEPARATOR ', ') AS columns, INDEX_TYPE AS type
FROM information_schema.STATISTICS WHERE ` + where + ` GROUP BY INDEX_NAME, NON_UNIQUE, INDEX_TYPE ORDER BY INDEX_NAME<>'PRIMARY', INDEX_NAME;
SHOW CREATE TABLE ` + db + "." + table + ";\n"
	_, sets, _, message, err := d.runDB(sql, q.Sudo, "")
	if err != nil {
		return DBTableView{}, err
	}
	view := DBTableView{Error: message}
	if len(sets) > 0 {
		view.Columns = sets[0].result
	}
	if len(sets) > 1 {
		view.Indexes = sets[1].result
	}
	if len(sets) > 2 && len(sets[2].result.Rows) == 1 && len(sets[2].result.Rows[0]) > 1 && sets[2].result.Rows[0][1] != nil {
		view.Create = *sets[2].result.Rows[0][1]
	}
	if message != "" || len(view.Columns.Rows) == 0 {
		if view.Error == "" {
			view.Error = "ไม่พบตารางนี้ หรือบัญชีนี้ไม่มีสิทธิ์อ่าน"
		}
		return view, nil
	}
	list := rowSelect(view.Columns.Rows)
	order := ""
	if q.Order != "" {
		for _, c := range view.Columns.Rows {
			if c[0] != nil && *c[0] == q.Order {
				name, _ := sqlIdent(q.Order)
				order = " ORDER BY " + name
				if q.Desc {
					order += " DESC"
				}
			}
		}
	}
	rows := fmt.Sprintf("SET SESSION TRANSACTION READ ONLY;\nSELECT %s FROM %s.%s%s LIMIT %d OFFSET %d;\n",
		strings.Join(list, ", "), db, table, order, dbPageRows+1, q.Offset)
	_, sets, _, message, err = d.runDB(rows, q.Sudo, "")
	if err != nil {
		return DBTableView{}, err
	}
	view.Error = message
	if len(sets) > 0 {
		view.Rows = sets[0].result
		if len(view.Rows.Rows) > dbPageRows {
			view.Rows.Rows, view.More = view.Rows.Rows[:dbPageRows], true
		}
	}
	return view, nil
}
