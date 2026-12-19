package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitSQL(t *testing.T) {
	parts, err := splitSQL("SELECT 'a;b', \"c\\\";\", `d;``e`; -- x;\n# y;\nSHOW TABLES /* z; */;;  ")
	if err != nil || len(parts) != 2 {
		t.Fatal(parts, err)
	}
	if parts[0].text != "SELECT 'a;b', \"c\\\";\", `d;``e`" || firstWord(parts[1].bare) != "SHOW" {
		t.Error(parts)
	}
	for _, bad := range []string{"SELECT 'x", "SELECT /* x", "SELECT `a"} {
		if _, err := splitSQL(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestBuildQuery(t *testing.T) {
	sql, st, err := buildQuery(DBQuery{Database: "shop`x", SQL: "select 1 -- note\n; (SELECT 2); with a as (select 1) select * from a"})
	if err != nil || len(st) != 3 {
		t.Fatal(sql, err)
	}
	for _, want := range []string{"SET SESSION TRANSACTION READ ONLY;", "USE `shop``x`;", "select 1 -- note\n;\nSELECT ROW_COUNT() AS __blushell_done_0;", "SELECT ROW_COUNT() AS __blushell_done_2;"} {
		if !strings.Contains(sql, want) {
			t.Errorf("missing %q in %s", want, sql)
		}
	}
	for _, read := range []string{
		"DELETE FROM t", "select 1; drop table t", "SELECT * FROM t INTO OUTFILE '/tmp/x'", "SELECT 1 /*!50000 , sleep(1) */",
		"SET GLOBAL x=1", "GRANT ALL ON *.* TO x", "CALL p()", "LOAD DATA INFILE 'x' INTO TABLE t",
	} {
		if _, _, err := buildQuery(DBQuery{SQL: read}); err == nil {
			t.Error("read-only accepted", read)
		}
	}
	// Words inside strings and comments do not count.
	if _, _, err := buildQuery(DBQuery{SQL: "SELECT 'DELETE FROM t INTO OUTFILE' /* drop */"}); err != nil {
		t.Error(err)
	}
	sql, _, err = buildQuery(DBQuery{SQL: "UPDATE t SET a=1 WHERE id=2", Write: true})
	if err != nil || !strings.Contains(sql, "sql_safe_updates=1") || strings.Contains(sql, "READ ONLY") {
		t.Error(sql, err)
	}
	for _, bad := range []DBQuery{{SQL: " ;; "}, {SQL: "DELIMITER //", Write: true}, {SQL: "SELECT 1", Database: "a\x00"}, {SQL: strings.Repeat("SELECT 1;", 51)}} {
		if _, _, err := buildQuery(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestParseDBXML(t *testing.T) {
	data := "<?xml version=\"1.0\"?>\n\n<resultset statement=\"SELECT\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\">\n  <row>\n\t<field name=\"id\">1</field>\n\t<field name=\"n\" xsi:nil=\"true\" />\n\t<field name=\"b\">\x00\xff&lt;</field>\n  </row>\n</resultset>\n" +
		"<?xml version=\"1.0\"?>\n\n<resultset statement=\"x\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\"></resultset>\n" +
		"<?xml version=\"1.0\"?>\n<resultset statement=\"y\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\">\n  <row>\n\t<field name=\"__blushell_done_0\">-1</field>\n  </row>\n  <row>\n\t<field name=\"x\">cut"
	sets, partial := parseDBXML([]byte(data))
	if !partial || len(sets) != 3 {
		t.Fatal(sets, partial)
	}
	r := sets[0].result
	if strings.Join(r.Columns, ",") != "id,n,b" || r.Rows[0][1] != nil || *r.Rows[0][2] != "\uFFFD\uFFFD<" {
		t.Error(r)
	}
	if len(sets[1].result.Rows) != 0 || sets[2].marker != "__blushell_done_0" || len(sets[2].result.Rows) != 1 {
		t.Error(sets[1:])
	}
}

func TestRowSelect(t *testing.T) {
	s := func(v string) *string { return &v }
	list := rowSelect([][]*string{{s("id"), s("int"), s("int")}, {s("pic`"), s("blob"), s("longblob")}, {s("body"), s("text"), s("text")}, {s("f"), s("bit(1)"), s("bit")}})
	got := strings.Join(list, " | ")
	for _, want := range []string{"`id`", "HEX(SUBSTRING(`pic```,1,48))", "CHAR_LENGTH(`body`)>2000", "BIN(`f`+0) AS `f`"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if sqlText("a'b") != "CONVERT(0x612762 USING utf8mb4)" {
		t.Error(sqlText("a'b"))
	}
}

// TestMariaDB runs against the throwaway server from tests/mariadb.sh.
func TestMariaDB(t *testing.T) {
	sock := os.Getenv("BLU_TEST_MARIADB")
	if sock == "" {
		t.Skip("run tests/mariadb.sh")
	}
	bin := t.TempDir()
	client, err := exec.LookPath("mariadb")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(bin, "mariadb"), []byte("#!/bin/sh\nexec "+client+" --no-defaults --socket="+sock+" \"$@\"\n"), 0700)
	dbRunner = func(script string, sudo bool, limit int64) ([]byte, string, error) {
		cmd := exec.Command("sh", "-s")
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader(script)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		return out, stderr.String(), err
	}
	defer func() { dbRunner = nil }()
	d := &Desktop{}
	q := func(sql string, write bool) DBReply {
		t.Helper()
		r, err := d.DBQuery(DBQuery{Database: "shop", SQL: sql, Write: write})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	setup, err := d.DBQuery(DBQuery{SQL: "CREATE DATABASE shop", Write: true})
	if err != nil || setup.Error != "" || !setup.Statements[0].Done || !strings.Contains(setup.Version, "MariaDB") {
		t.Fatal(setup, err)
	}
	r := q("CREATE TABLE items(id INT PRIMARY KEY, name VARCHAR(20), note TEXT, pic BLOB, flag BIT(1));"+
		"INSERT INTO items VALUES (1,'a\tb;',NULL,0x00ff41,1),(2,'NULL',REPEAT('x',3000),NULL,0);"+
		"UPDATE items SET name='z' WHERE id=2; CREATE VIEW v AS SELECT id FROM items", true)
	if r.Error != "" || r.Statements[1].Affected != 2 || r.Statements[2].Affected != 1 || r.Statements[0].Affected != -1 || !r.Statements[3].Done {
		t.Fatal(r)
	}
	r = q("SELECT id, name, note FROM items ORDER BY id; SELECT * FROM items WHERE 0; SHOW TABLES", false)
	res := r.Statements[0].Results[0]
	if r.Error != "" || len(res.Rows) != 2 || *res.Rows[0][1] != "a\tb;" || res.Rows[0][2] != nil || *res.Rows[1][1] != "z" || len(*res.Rows[1][2]) != 3000 {
		t.Fatal(r)
	}
	if len(r.Statements[1].Results) != 1 || len(r.Statements[1].Results[0].Rows) != 0 || len(r.Statements[2].Results[0].Rows) != 2 {
		t.Error("empty result or SHOW", r.Statements[1:])
	}
	// The read-only session refuses a write that slips past the keyword check.
	r = q("SELECT 1; SELECT * FROM missing; SELECT 3", false)
	if !r.Statements[0].Done || r.Failed != 1 || !strings.Contains(r.Error, "doesn't exist") || strings.Contains(r.Error, "at line") || r.Statements[2].Done {
		t.Error(r)
	}
	r = q("UPDATE items SET name='all'", true)
	if r.Failed != 0 || !strings.Contains(r.Error, "safe update") {
		t.Error("safe updates", r)
	}
	r = q("SELECT seq FROM seq_1_to_1500", false)
	if res := r.Statements[0].Results[0]; len(res.Rows) != dbRowLimit || !res.Truncated {
		t.Error("row limit", len(res.Rows), res.Truncated)
	}
	if _, err := d.DBQuery(DBQuery{SQL: "system id", Write: true}); err != nil {
		t.Fatal(err)
	}
	if r := q("\\! id", true); r.Error == "" {
		t.Error("client command ran", r)
	}

	o, err := d.DBOverview(false)
	if err != nil {
		t.Fatal(err)
	}
	var shop *DBDatabase
	for i := range o.Databases {
		if o.Databases[i].Name == "shop" {
			shop = &o.Databases[i]
		}
	}
	if shop == nil || shop.Tables != 2 || shop.System || len(o.Accounts) == 0 {
		t.Fatal(o)
	}
	tables, err := d.DBTables(false, "shop")
	if err != nil || len(tables.Statements[0].Results[0].Rows) != 2 {
		t.Fatal(tables, err)
	}
	view, err := d.DBTable(DBTableQuery{Database: "shop", Table: "items", Order: "id", Desc: true})
	if err != nil || view.Error != "" || len(view.Columns.Rows) != 5 || !strings.Contains(view.Create, "CREATE TABLE `items`") || len(view.Indexes.Rows) != 1 {
		t.Fatal(view, err)
	}
	rows := view.Rows.Rows
	if len(rows) != 2 || *rows[0][0] != "2" || !strings.HasSuffix(*rows[0][2], "…") || *rows[1][3] != "0x00FF41" || *rows[1][4] != "1" || view.More {
		t.Error(view.Rows)
	}
	if view, _ := d.DBTable(DBTableQuery{Database: "shop", Table: "v"}); !strings.Contains(view.Create, "VIEW") {
		t.Error("view", view)
	}
	if view, _ := d.DBTable(DBTableQuery{Database: "shop", Table: "nope"}); view.Error == "" {
		t.Error("missing table")
	}
}
