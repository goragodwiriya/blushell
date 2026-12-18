package main

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The health check reads facts with one embedded script and judges them here,
// so every threshold is testable. Nothing in the script changes the server.
//
//go:embed health.sh
var healthScript string

type HealthFix struct {
	Label  string
	Kind   string // command, log, editor or report
	Code   string // health/<fix> or a report code for command and report kinds
	Target string // unit, IP or mount for commands; path for editor and log
	Unit   string // journal unit for log fixes
	Write  bool
}

type HealthFinding struct {
	ID, Level, Group, Title, Detail string // Level: critical, warning, info or ok
	Evidence                        []string
	Fixes                           []HealthFix
}

type HealthReport struct {
	Findings []HealthFinding
	Root     bool
	Skipped  []string
	Checked  int64
}

type healthFacts struct {
	root                          bool
	cores                         int
	load                          [3]float64
	memTotal, memAvail            int64
	swapTotal, swapFree           int64
	disks, inodes                 []mountUse
	reboot                        []string
	rebootSeen                    bool
	updates, security             int
	updatesKnown                  bool
	ntpSynced, ntpEnabled         string
	failed                        []string
	failLog                       map[string][]string
	oom                           int
	oomKnown                      bool
	journalBytes                  int64
	web                           map[string]bool
	webErr                        map[string][]string
	certs                         map[string]time.Time
	certsChecked                  bool
	ufw, f2b                      string
	sshd                          map[string]string
	scans                         []scanHit
	scanLogs                      int
	scanChecked, end, ufwSeen     bool
	sshdSeen, ntpSeen, f2bSeen    bool
	webChecked, journalSizeKnown  bool
	failedChecked, loadSeen, mems bool
}

type mountUse struct {
	Mount         string
	Percent       int
	Size, UsedKiB int64
}

type scanHit struct {
	IP    string
	Count int
}

func parseHealth(data []byte) (healthFacts, error) {
	f := healthFacts{failLog: map[string][]string{}, web: map[string]bool{}, webErr: map[string][]string{},
		certs: map[string]time.Time{}, sshd: map[string]string{}, cores: 1}
	started := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !started {
			if fields[0] == "BLUHEALTH" && len(fields) == 2 {
				started, f.root = true, fields[1] == "1"
			}
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
		switch fields[0] {
		case "CPU":
			if n, err := strconv.Atoi(rest); err == nil && n > 0 {
				f.cores = n
			}
		case "LOAD":
			if len(fields) == 4 {
				for i := range f.load {
					f.load[i], _ = strconv.ParseFloat(fields[i+1], 64)
				}
				f.loadSeen = true
			}
		case "MEM":
			if len(fields) == 5 {
				f.memTotal, _ = strconv.ParseInt(fields[1], 10, 64)
				f.memAvail, _ = strconv.ParseInt(fields[2], 10, 64)
				f.swapTotal, _ = strconv.ParseInt(fields[3], 10, 64)
				f.swapFree, _ = strconv.ParseInt(fields[4], 10, 64)
				f.mems = f.memTotal > 0
			}
		case "DISK":
			// DISK <size KiB> <used KiB> <percent%> <mount>
			if len(fields) == 5 {
				size, _ := strconv.ParseInt(fields[1], 10, 64)
				used, _ := strconv.ParseInt(fields[2], 10, 64)
				p, err := strconv.Atoi(strings.TrimSuffix(fields[3], "%"))
				if err == nil && size > 0 && strings.HasPrefix(fields[4], "/") {
					f.disks = append(f.disks, mountUse{fields[4], p, size, used})
				}
			}
		case "INODE":
			if len(fields) == 3 {
				p, err := strconv.Atoi(strings.TrimSuffix(fields[1], "%"))
				if err == nil && strings.HasPrefix(fields[2], "/") {
					f.inodes = append(f.inodes, mountUse{Mount: fields[2], Percent: p})
				}
			}
		case "REBOOT":
			f.rebootSeen = true
			for _, p := range fields[1:] {
				f.reboot = append(f.reboot, cleanLine(p))
			}
		case "UPDATES":
			if len(fields) == 3 {
				n, err1 := strconv.Atoi(fields[1])
				s, err2 := strconv.Atoi(fields[2])
				if err1 == nil && err2 == nil {
					f.updates, f.security, f.updatesKnown = n, s, true
				}
			}
		case "NTP":
			f.ntpSeen = true
			if len(fields) > 1 {
				f.ntpSynced = fields[1]
			}
			if len(fields) > 2 {
				f.ntpEnabled = fields[2]
			}
		case "FAILCHECK":
			f.failedChecked = true
		case "FAILED":
			if len(fields) == 2 && logUnit.MatchString(fields[1]) {
				f.failed = append(f.failed, fields[1])
			}
		case "FAILLOG":
			if len(fields) >= 2 && len(f.failLog[fields[1]]) < 4 {
				f.failLog[fields[1]] = append(f.failLog[fields[1]], cleanLine(strings.TrimSpace(strings.TrimPrefix(rest, fields[1]))))
			}
		case "OOM":
			if n, err := strconv.Atoi(rest); err == nil {
				f.oom, f.oomKnown = n, true
			}
		case "JOURNAL":
			if n, err := strconv.ParseInt(rest, 10, 64); err == nil {
				f.journalBytes, f.journalSizeKnown = n, true
			}
		case "WEBCHECK":
			f.webChecked = true
		case "WEBCONF":
			if len(fields) == 3 {
				f.web[fields[1]] = fields[2] == "ok"
			}
		case "WEBERR":
			if len(fields) >= 2 && len(f.webErr[fields[1]]) < 3 {
				f.webErr[fields[1]] = append(f.webErr[fields[1]], cleanLine(strings.TrimSpace(strings.TrimPrefix(rest, fields[1]))))
			}
		case "CERTCHECK":
			f.certsChecked = true
		case "CERT":
			// CERT <name> <openssl notAfter, e.g. "Mar  1 12:00:00 2027 GMT">
			if len(fields) >= 3 && siteDomain.MatchString(strings.ToLower(fields[1])) {
				at, err := time.Parse("Jan _2 15:04:05 2006 MST", strings.Join(fields[2:], " "))
				if err == nil {
					f.certs[fields[1]] = at
				}
			}
		case "UFW":
			f.ufwSeen = true
			f.ufw = strings.ToLower(rest)
		case "F2B":
			f.f2bSeen = true
			f.f2b = rest
		case "SSHDCHECK":
			f.sshdSeen = true
		case "SSHD":
			if len(fields) == 3 {
				f.sshd[fields[1]] = strings.ToLower(fields[2])
			}
		case "SCANLOGS":
			f.scanChecked = true
			f.scanLogs, _ = strconv.Atoi(rest)
		case "SCAN":
			if len(fields) == 3 {
				ip := net.ParseIP(fields[1])
				n, err := strconv.Atoi(fields[2])
				if ip != nil && err == nil && ip.String() == fields[1] {
					f.scans = append(f.scans, scanHit{fields[1], n})
				}
			}
		case "END":
			f.end = true
		}
	}
	if !started || !f.end {
		return f, errors.New("ผลตรวจสุขภาพไม่ครบ ลองตรวจอีกครั้ง")
	}
	return f, nil
}

func size(kib int64) string {
	return logSizeText(kib * 1024)
}

func logSizeText(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func command(label, code, target string, write bool) HealthFix {
	return HealthFix{Label: label, Kind: "command", Code: "health/" + code, Target: target, Write: write}
}

// judgeHealth turns facts into findings. "ok" findings list what passed so
// that an empty report never looks like a check that did not run.
func judgeHealth(f healthFacts, now time.Time) HealthReport {
	r := HealthReport{Findings: []HealthFinding{}, Root: f.root, Skipped: []string{}, Checked: now.Unix()}
	add := func(h HealthFinding) { r.Findings = append(r.Findings, h) }
	ok := func(id, group, title, detail string) {
		add(HealthFinding{ID: id, Level: "ok", Group: group, Title: title, Detail: detail})
	}

	// Disk space and inodes
	worst := ""
	for _, d := range f.disks {
		level := ""
		switch {
		case d.Percent >= 90:
			level = "critical"
		case d.Percent >= 80:
			level = "warning"
		}
		if level == "" {
			continue
		}
		worst = level
		add(HealthFinding{ID: "disk:" + d.Mount, Level: level, Group: "system",
			Title:    fmt.Sprintf("พื้นที่ดิสก์ %s ใช้ไป %d%%", d.Mount, d.Percent),
			Detail:   fmt.Sprintf("ใช้ %s จาก %s เมื่อเต็มแล้วบริการและฐานข้อมูลจะเขียนไฟล์ไม่ได้", size(d.UsedKiB), size(d.Size)),
			Evidence: []string{"df: " + d.Mount + " " + strconv.Itoa(d.Percent) + "%"},
			Fixes: []HealthFix{command("ดูโฟลเดอร์ที่ใหญ่ที่สุด", "big-dirs", d.Mount, false),
				command("ล้างแคชแพ็กเกจ apt", "apt-clean", "", true)},
		})
	}
	for _, d := range f.inodes {
		if d.Percent >= 80 {
			level := "warning"
			if d.Percent >= 90 {
				level = "critical"
			}
			worst = level
			add(HealthFinding{ID: "inode:" + d.Mount, Level: level, Group: "system",
				Title:  fmt.Sprintf("Inode ของ %s ใช้ไป %d%%", d.Mount, d.Percent),
				Detail: "ไฟล์เล็กจำนวนมาก เช่น Session หรือแคช ทำให้สร้างไฟล์ใหม่ไม่ได้แม้พื้นที่ยังเหลือ",
				Fixes:  []HealthFix{command("นับไฟล์ตามโฟลเดอร์", "inode-dirs", d.Mount, false)},
			})
		}
	}
	if worst == "" && len(f.disks) > 0 {
		ok("disk", "system", "พื้นที่ดิสก์และ Inode", fmt.Sprintf("ทุก %d จุดเมานต์ใช้ไม่ถึง 80%%", len(f.disks)))
	}

	// Memory, swap and load
	if f.mems {
		availPct := 100 * float64(f.memAvail) / float64(f.memTotal)
		swapUsed := f.swapTotal - f.swapFree
		switch {
		case availPct < 5:
			add(HealthFinding{ID: "memory", Level: "critical", Group: "system", Title: fmt.Sprintf("หน่วยความจำเหลือ %.1f%%", availPct),
				Detail: "ระบบอาจเริ่มฆ่าโปรเซสเมื่อหน่วยความจำหมด ตรวจโปรเซสที่ใช้มากที่สุดในหน้าภาพรวม",
				Fixes:  []HealthFix{command("โปรเซสที่ใช้หน่วยความจำมากที่สุด", "top-mem", "", false)}})
		case availPct < 10:
			add(HealthFinding{ID: "memory", Level: "warning", Group: "system", Title: fmt.Sprintf("หน่วยความจำเหลือ %.1f%%", availPct),
				Detail: "ใกล้หมด ตรวจโปรเซสที่ใช้มากหรือพิจารณาเพิ่ม RAM",
				Fixes:  []HealthFix{command("โปรเซสที่ใช้หน่วยความจำมากที่สุด", "top-mem", "", false)}})
		case f.swapTotal > 0 && swapUsed*100/f.swapTotal >= 80:
			add(HealthFinding{ID: "swap", Level: "warning", Group: "system", Title: fmt.Sprintf("Swap ใช้ไป %d%%", swapUsed*100/f.swapTotal),
				Detail: "หน่วยความจำเคยตึงจนต้องย้ายข้อมูลลง Swap ระบบอาจช้าลงเมื่อเรียกข้อมูลกลับ",
				Fixes:  []HealthFix{command("โปรเซสที่ใช้ Swap มากที่สุด", "top-swap", "", false)}})
		default:
			ok("memory", "system", "หน่วยความจำ", fmt.Sprintf("เหลือใช้ได้ %.0f%% · Swap ใช้ %s", availPct, size(swapUsed)))
		}
	}
	if f.loadSeen {
		per := f.load[2] / float64(f.cores)
		title := fmt.Sprintf("โหลดเฉลี่ย 15 นาที %.2f ต่อ %d vCPU", f.load[2], f.cores)
		switch {
		case per >= 2:
			add(HealthFinding{ID: "load", Level: "critical", Group: "system", Title: title, Detail: "งานรอคิวมากกว่าสองเท่าของจำนวน CPU ต่อเนื่อง 15 นาที",
				Fixes: []HealthFix{command("โปรเซสที่ใช้ CPU มากที่สุด", "top-cpu", "", false)}})
		case per >= 1:
			add(HealthFinding{ID: "load", Level: "warning", Group: "system", Title: title, Detail: "CPU ทำงานเต็มต่อเนื่อง ตรวจโปรเซสที่ใช้มากที่สุดหรืองานที่ค้าง I/O",
				Fixes: []HealthFix{command("โปรเซสที่ใช้ CPU มากที่สุด", "top-cpu", "", false)}})
		default:
			ok("load", "system", "โหลดของ CPU", title)
		}
	}
	if f.oomKnown && f.oom > 0 {
		add(HealthFinding{ID: "oom", Level: "warning", Group: "system", Title: fmt.Sprintf("Kernel ฆ่าโปรเซสเพราะหน่วยความจำหมด %d ครั้งใน 24 ชั่วโมง", f.oom),
			Detail: "บริการที่ถูกฆ่าอาจเริ่มใหม่เองหรือหยุดไป ดูชื่อโปรเซสใน Log ของ Kernel",
			Fixes:  []HealthFix{command("ดูเหตุการณ์ OOM", "oom", "", false), {Label: "เปิด Log ของ Kernel", Kind: "log", Code: "kernel"}}})
	}

	// Updates, reboot, time
	if f.rebootSeen {
		h := HealthFinding{ID: "reboot", Level: "warning", Group: "system", Title: "ต้องรีบูตเพื่อใช้ Kernel หรือไลบรารีที่อัปเดตแล้ว",
			Detail: "จนกว่าจะรีบูต ระบบยังใช้รุ่นเก่าที่อาจมีช่องโหว่ เลือกช่วงเวลาที่มีผู้ใช้น้อย",
			Fixes:  []HealthFix{command("ดูแพ็กเกจที่ต้องรีบูต", "reboot-pkgs", "", false), command("รีบูตเครื่อง", "reboot", "", true)}}
		if len(f.reboot) > 0 {
			h.Evidence = []string{strings.Join(f.reboot, " ")}
		}
		add(h)
	}
	if f.updatesKnown {
		switch {
		case f.security > 0:
			add(HealthFinding{ID: "updates", Level: "warning", Group: "security", Title: fmt.Sprintf("อัปเดตความปลอดภัย %d รายการ จากทั้งหมด %d", f.security, f.updates),
				Detail: "แพ็กเกจที่มีช่องโหว่ที่เผยแพร่แล้ว ควรติดตั้งโดยเร็ว",
				Fixes:  []HealthFix{command("ดูรายการ", "updates-list", "", false), command("ติดตั้งอัปเดต", "apt-upgrade", "", true)}})
		case f.updates > 0:
			add(HealthFinding{ID: "updates", Level: "info", Group: "security", Title: fmt.Sprintf("มีอัปเดต %d รายการ", f.updates),
				Detail: "ไม่มีรายการด้านความปลอดภัย ติดตั้งตามรอบบำรุงรักษาได้",
				Fixes:  []HealthFix{command("ดูรายการ", "updates-list", "", false), command("ติดตั้งอัปเดต", "apt-upgrade", "", true)}})
		default:
			ok("updates", "security", "แพ็กเกจ", "ไม่มีอัปเดตที่ค้าง")
		}
	}
	if f.ntpSeen && f.ntpSynced != "" {
		if f.ntpSynced != "yes" {
			h := HealthFinding{ID: "time", Level: "warning", Group: "system", Title: "นาฬิกาเครื่องไม่ได้ซิงก์กับ NTP",
				Detail: "เวลาที่คลาดทำให้ใบรับรอง, Log และงานตามเวลาผิดพลาดได้"}
			if f.ntpEnabled != "yes" {
				h.Fixes = []HealthFix{command("เปิดการซิงก์เวลา", "ntp-on", "", true)}
			} else {
				h.Fixes = []HealthFix{command("ตรวจสถานะการซิงก์", "ntp-status", "", false)}
			}
			add(h)
		} else {
			ok("time", "system", "เวลาเครื่อง", "ซิงก์กับ NTP แล้ว")
		}
	}

	// Services
	for _, u := range f.failed {
		fixes := []HealthFix{command("ดูสถานะ", "status", u, false), command("เริ่มใหม่", "restart", u, true),
			{Label: "เปิดใน Log", Kind: "log", Code: "journal", Unit: u}, command("ล้างสถานะขัดข้อง", "reset-failed", u, true)}
		detail := "บริการหยุดด้วยข้อผิดพลาด ดูข้อความล่าสุดก่อนเริ่มใหม่"
		if strings.HasPrefix(u, "certbot") {
			detail = "การต่ออายุใบรับรองครั้งล่าสุดไม่สำเร็จ หากปล่อยไว้ HTTPS จะหมดอายุ ทดสอบด้วย dry-run ก่อน"
			fixes = append([]HealthFix{command("ทดสอบต่ออายุ (dry-run)", "cert-dry", "", true)}, fixes...)
			fixes = append(fixes, HealthFix{Label: "เปิด Log ของ certbot", Kind: "log", Target: "/var/log/letsencrypt/letsencrypt.log"})
		}
		add(HealthFinding{ID: "failed:" + u, Level: "critical", Group: "services", Title: "บริการขัดข้อง: " + strings.TrimSuffix(u, ".service"),
			Detail: detail, Evidence: f.failLog[u], Fixes: fixes})
	}
	if f.failedChecked && len(f.failed) == 0 {
		ok("services", "services", "บริการ systemd", "ไม่มีบริการขัดข้อง")
	}
	if f.journalSizeKnown && f.journalBytes > 2<<30 {
		add(HealthFinding{ID: "journal", Level: "info", Group: "system", Title: "Journal ใช้พื้นที่ " + logSizeText(f.journalBytes),
			Detail: "ลดขนาด Journal เก่าลงเหลือ 500 MiB ได้โดยไม่กระทบ Log ล่าสุด",
			Fixes:  []HealthFix{command("ลด Journal เหลือ 500 MiB", "journal-vacuum", "", true)}})
	}

	// Web server and certificates
	if f.webChecked {
		names := []string{}
		for name := range f.web {
			names = append(names, name)
		}
		sort.Strings(names)
		good := []string{}
		for _, name := range names {
			if f.web[name] {
				good = append(good, name)
				continue
			}
			report := map[string]string{"nginx": "nginx", "apache": "apache"}[name]
			add(HealthFinding{ID: "web:" + name, Level: "critical", Group: "web", Title: "ค่าตั้ง " + name + " ตรวจไม่ผ่าน",
				Detail:   "การโหลดค่าใหม่หรือรีสตาร์ตครั้งถัดไปจะล้มเหลว เว็บทุกเว็บบนเครื่องอาจหยุด แก้ก่อนโหลดใหม่",
				Evidence: f.webErr[name], Fixes: []HealthFix{{Label: "ดูผลตรวจเต็ม", Kind: "report", Code: report}}})
		}
		if len(good) > 0 {
			ok("web", "web", "ค่าตั้งเว็บเซิร์ฟเวอร์", strings.Join(good, ", ")+" ตรวจผ่าน")
		}
	} else {
		r.Skipped = append(r.Skipped, "ค่าตั้ง Nginx/Apache")
	}
	if f.certsChecked {
		names := []string{}
		for name := range f.certs {
			names = append(names, name)
		}
		sort.Strings(names)
		soon := 0
		for _, name := range names {
			days := int(f.certs[name].Sub(now).Hours() / 24)
			level := ""
			title := fmt.Sprintf("ใบรับรอง %s หมดอายุในอีก %d วัน", name, days)
			switch {
			case days < 0:
				level, title = "critical", "ใบรับรอง "+name+" หมดอายุแล้ว"
			case days < 7:
				level = "critical"
			case days < 21:
				level = "warning"
			}
			if level == "" {
				continue
			}
			soon++
			add(HealthFinding{ID: "cert:" + name, Level: level, Group: "web", Title: title,
				Detail:   "Certbot ต่ออายุอัตโนมัติเมื่อเหลือไม่ถึง 30 วัน หากยังใกล้หมดแสดงว่าการต่ออายุล้มเหลว ตรวจ DNS และพอร์ต 80",
				Evidence: []string{"notAfter " + f.certs[name].UTC().Format("2006-01-02 15:04 UTC")},
				Fixes: []HealthFix{command("ทดสอบต่ออายุ (dry-run)", "cert-dry", "", true), command("ต่ออายุเมื่อถึงกำหนด", "cert-renew", "", true),
					{Label: "เปิด Log ของ certbot", Kind: "log", Target: "/var/log/letsencrypt/letsencrypt.log"}}})
		}
		if soon == 0 && len(names) > 0 {
			ok("certs", "web", "ใบรับรอง Let's Encrypt", fmt.Sprintf("%d ใบ เหลืออายุมากกว่า 21 วัน", len(names)))
		}
	} else {
		r.Skipped = append(r.Skipped, "วันหมดอายุใบรับรอง")
	}

	// Security
	if f.ufwSeen {
		switch {
		case f.ufw == "active":
			ok("firewall", "security", "Firewall", "UFW เปิดใช้งาน")
		case f.ufw == "inactive":
			add(HealthFinding{ID: "firewall", Level: "warning", Group: "security", Title: "UFW ปิดอยู่",
				Detail: "ทุกพอร์ตที่บริการเปิดไว้รับการเชื่อมต่อจากภายนอกได้ ก่อนเปิด UFW ให้อนุญาตพอร์ต SSH ไม่เช่นนั้นจะเข้าเครื่องไม่ได้",
				Fixes:  []HealthFix{command("ดูพอร์ตที่เปิดรับ", "listening", "", false)}})
		case f.ufw == "none":
			add(HealthFinding{ID: "firewall", Level: "info", Group: "security", Title: "ไม่พบ UFW",
				Detail: "เครื่องอาจใช้ Firewall อื่นหรือ Security Group ของผู้ให้บริการ ตรวจพอร์ตที่เปิดรับเทียบกับที่ตั้งใจ",
				Fixes:  []HealthFix{command("ดูพอร์ตที่เปิดรับ", "listening", "", false)}})
		default:
			r.Skipped = append(r.Skipped, "สถานะ UFW")
		}
	}
	if f.f2bSeen {
		switch f.f2b {
		case "active":
			ok("fail2ban", "security", "Fail2ban", "ทำงานอยู่")
		case "none":
			add(HealthFinding{ID: "fail2ban", Level: "info", Group: "security", Title: "ไม่ได้ติดตั้ง Fail2ban",
				Detail: "ไม่มีการบล็อก IP ที่เดารหัสผ่าน SSH หรือสแกนเว็บซ้ำ ๆ อัตโนมัติ"})
		default:
			add(HealthFinding{ID: "fail2ban", Level: "warning", Group: "security", Title: "Fail2ban ไม่ทำงาน (" + cleanLine(f.f2b) + ")",
				Detail: "ติดตั้งแล้วแต่ไม่ได้ป้องกัน ตรวจ Log แล้วเริ่มบริการ",
				Fixes: []HealthFix{command("เริ่มและเปิดเมื่อบูต", "f2b-start", "", true),
					{Label: "เปิด Log ของ Fail2ban", Kind: "log", Code: "journal", Unit: "fail2ban.service"}}})
		}
	}
	if f.sshdSeen {
		root, password := f.sshd["permitrootlogin"], f.sshd["passwordauthentication"]
		if root == "yes" && password == "yes" {
			add(HealthFinding{ID: "sshd", Level: "warning", Group: "security", Title: "SSH ให้ root เข้าสู่ระบบด้วยรหัสผ่าน",
				Detail:   "ตั้ง PermitRootLogin prohibit-password หรือ no และใช้กุญแจ SSH ตรวจว่ากุญแจของคุณใช้ได้ก่อน แล้วตรวจค่า SSH หลังบันทึก",
				Evidence: []string{"permitrootlogin " + root, "passwordauthentication " + password},
				Fixes:    []HealthFix{{Label: "แก้ไข sshd_config", Kind: "editor", Target: "/etc/ssh/sshd_config"}}})
		} else if root != "" {
			ok("sshd", "security", "การเข้าสู่ระบบ SSH", "root ไม่สามารถเข้าด้วยรหัสผ่าน")
		}
	} else {
		r.Skipped = append(r.Skipped, "ค่าตั้ง SSH")
	}
	if f.scanChecked {
		if len(f.scans) > 0 {
			h := HealthFinding{ID: "scan", Level: "warning", Group: "security",
				Title:  fmt.Sprintf("พบ %d IP สแกนเว็บด้วยคำขอที่ถูกปฏิเสธจำนวนมาก", len(f.scans)),
				Detail: fmt.Sprintf("นับ 401, 403, 404 และ 444 จาก 5,000 บรรทัดล่าสุดของ %d ไฟล์ Access Log ตรวจก่อนบล็อกว่าไม่ใช่ CDN, Proxy หรือ IP ของคุณเอง", f.scanLogs)}
			for _, s := range f.scans {
				h.Evidence = append(h.Evidence, fmt.Sprintf("%s · %d คำขอ", s.IP, s.Count))
				if f.ufw == "active" {
					h.Fixes = append(h.Fixes, command("บล็อก "+s.IP+" ด้วย UFW", "block-ip", s.IP, true))
				}
			}
			add(h)
		} else {
			ok("scan", "security", "การสแกนเว็บ", fmt.Sprintf("ไม่พบ IP ที่ถูกปฏิเสธเกิน 100 ครั้งใน %d ไฟล์ Access Log", f.scanLogs))
		}
	}
	if !f.root {
		r.Skipped = append(r.Skipped, "Access Log ของลูกค้า")
	}

	rank := map[string]int{"critical": 0, "warning": 1, "info": 2, "ok": 3}
	sort.SliceStable(r.Findings, func(i, j int) bool { return rank[r.Findings[i].Level] < rank[r.Findings[j].Level] })
	return r
}

func (d *Desktop) CheckHealth(sudo bool) (HealthReport, error) {
	data, _, err := d.runLog(healthScript, sudo, 1<<20)
	if err != nil {
		return HealthReport{}, err
	}
	facts, err := parseHealth(data)
	if err != nil {
		return HealthReport{}, err
	}
	if !facts.root {
		facts.webChecked, facts.certsChecked = false, false
	}
	return judgeHealth(facts, time.Now()), nil
}

// Fixes are fixed commands. A target is a unit, an IP or a mount point and
// is validated by kind before it becomes a quoted argument.
var healthFixes = map[string]string{
	"status":         "systemctl status --no-pager -l -- {unit}",
	"restart":        "systemctl restart -- {unit} && systemctl status --no-pager -- {unit}",
	"reset-failed":   "systemctl reset-failed -- {unit}",
	"cert-dry":       "certbot renew --dry-run",
	"cert-renew":     "certbot renew",
	"updates-list":   "apt list --upgradable",
	"apt-upgrade":    "apt-get update && apt-get upgrade",
	"apt-clean":      "apt-get clean && df -h /",
	"reboot-pkgs":    "cat /var/run/reboot-required.pkgs",
	"reboot":         "systemctl reboot",
	"ntp-on":         "timedatectl set-ntp true && timedatectl",
	"ntp-status":     "timedatectl timesync-status || timedatectl",
	"journal-vacuum": "journalctl --vacuum-size=500M",
	"oom":            "journalctl -k --since -24h --no-pager | grep -i -E 'out of memory|oom-kill|killed process'",
	"top-mem":        "ps -eo pid,user,rss,pmem,comm --sort=-rss | head -n 20",
	"top-cpu":        "ps -eo pid,user,pcpu,etime,comm --sort=-pcpu | head -n 20",
	"top-swap":       "for f in /proc/[0-9]*/status; do awk '/^Name:/{n=$2}/^VmSwap:/{if($2>0)print $2, n}' \"$f\" 2>/dev/null; done | sort -rn | head -n 20",
	"big-dirs":       "du -xh --max-depth=2 -- {mount} 2>/dev/null | sort -rh | head -n 25",
	"inode-dirs":     "du -x --inodes --max-depth=2 -- {mount} 2>/dev/null | sort -rn | head -n 25",
	"listening":      "ss -tulpn",
	"f2b-start":      "systemctl enable --now fail2ban && fail2ban-client status",
	"block-ip":       "ufw insert 1 deny from {ip} to any && ufw status numbered | head -n 15",
}

func healthCommand(code, target string, elevate bool) (string, error) {
	bad := errors.New("งานแก้ไขนี้ไม่รองรับหรือเป้าหมายไม่ถูกต้อง")
	body, ok := healthFixes[code]
	if !ok {
		return "", bad
	}
	switch {
	case strings.Contains(body, "{unit}"):
		if !logUnit.MatchString(target) {
			return "", bad
		}
		body = strings.ReplaceAll(body, "{unit}", quote(target))
	case strings.Contains(body, "{ip}"):
		ip := net.ParseIP(target)
		if ip == nil || ip.String() != target || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() {
			return "", errors.New("บล็อกได้เฉพาะ IP สาธารณะ")
		}
		body = strings.ReplaceAll(body, "{ip}", target)
	case strings.Contains(body, "{mount}"):
		if target != "/" && !validPath(target) {
			return "", bad
		}
		body = strings.ReplaceAll(body, "{mount}", quote(target))
	default:
		if target != "" {
			return "", bad
		}
	}
	if elevate {
		return "sudo -- sh -c " + quote(body), nil
	}
	return body, nil
}
