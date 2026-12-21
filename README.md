<p align="center"><img src="packaging/blushell.svg" width="88" alt=""></p>

# BluShell

โปรแกรม SSH บนเดสก์ท็อปสำหรับดูแลเซิร์ฟเวอร์ Linux หน้าจอภาษาไทย ใช้แทน PuTTY ได้ในงานประจำวัน มี Terminal หลายแท็บ ไฟล์ SFTP พร้อมคิวโอนไฟล์ แก้ไฟล์ตั้งค่า (รวมไฟล์ของ root ผ่าน sudo) ส่งต่อพอร์ต อ่าน Log ตรวจสุขภาพเครื่อง ฐานข้อมูล MariaDB บัญชีผู้ใช้ และงานโฮสติ้ง ทุกอย่างทำงานผ่าน SSH ไม่ต้องติดตั้ง Agent หรือหน้าเว็บจัดการบนเซิร์ฟเวอร์

*BluShell is a free, open-source desktop SSH client for managing Linux servers, for Linux and Windows. Its interface is in Thai.*

[เว็บไซต์](https://goragodwiriya.github.io/blushell/) · [ดาวน์โหลด](https://github.com/goragodwiriya/blushell/releases/latest) · [คู่มือการใช้งาน](docs/manual.md)

![หน้าภาพรวมของเซิร์ฟเวอร์](docs/overview.png)

## ความสามารถ

- **Terminal** หลายแท็บ ค้นหาข้อความย้อนหลัง ปรับขนาดตัวอักษร บันทึกเป็นไฟล์ และเชื่อมต่อใหม่ในแท็บเดิม
- **ไฟล์ SFTP** อัปโหลดและดาวน์โหลดหลายไฟล์หรือทั้งโฟลเดอร์ในคิวเบื้องหลัง ลากวางได้ และไม่มีไฟล์ครึ่งเดียวแทนไฟล์เดิม
- **แก้ไขไฟล์** ในแอป ตรวจส่วนต่างก่อนบันทึก ไม่บันทึกทับเมื่อไฟล์ถูกแก้จากที่อื่น และใช้ sudo กับไฟล์ของ root ได้
- **ส่งต่อพอร์ต** Local, Remote และ SOCKS5 (`-L`, `-R`, `-D`) จำในโปรไฟล์ให้เปิดเองทุกครั้งที่เชื่อมต่อ
- **Log** Journal ทั้งระบบหรือรายบริการ Kernel และไฟล์ใน `/var/log` กรอง ค้นหา และติดตามบรรทัดใหม่
- **ตรวจสุขภาพ** ดิสก์ หน่วยความจำ บริการที่ขัดข้อง ใบรับรอง อัปเดต และ Firewall พร้อมปุ่มแก้ที่แสดงคำสั่งก่อนเรียกใช้
- **ขนาดโฟลเดอร์** แบบ tree เริ่มที่ / โฟลเดอร์และไฟล์ใหญ่เรียงจากใหญ่ไปเล็ก กางดูทีละชั้น อ่านด้วย `du -x` ผ่าน `sudo -n` ถ้าได้ อ่านอย่างเดียว กดหยุดได้ และเปิดโฟลเดอร์ในหน้าไฟล์ SFTP
- **ฐานข้อมูล** MariaDB/MySQL ผ่านโปรแกรม `mariadb` บนเครื่อง ไม่ต้องเปิดพอร์ตฐานข้อมูล ดูตาราง เรียก SQL และสำรองฐาน
- **Dashboard สด** CPU, RAM, Disk I/O, เครือข่าย บริการ systemd และโปรเซส และ **ภาพรวมหลายเครื่อง** สูงสุด 4 เครื่อง
- **บัญชีผู้ใช้ เครื่องมือ และโฮสติ้ง** 90 งานบน Debian/Ubuntu เช่นเว็บ Nginx/Apache, PHP-FPM, DNS, SSL, เมล และสำรองข้อมูล ทุกงานแสดงคำสั่งให้ตรวจก่อนเรียกใช้

ใช้แทน PuTTY ได้ เพราะอ่านกุญแจ OpenSSH, PEM และ PuTTY `.ppk` รุ่น 2 และ 3 ใช้ ssh-agent หรือ Pageant นำเข้าเครื่องจาก `~/.ssh/config` และ Session ของ PuTTY เทียบ Host Key กับ `known_hosts` และที่ PuTTY จำไว้ เชื่อมต่อผ่าน Jump host และตอบคำถาม MFA/OTP เช่น Google Authenticator หรือ Duo ยังไม่รองรับ Serial และ Telnet

## ติดตั้ง

ไฟล์ทั้งหมดอยู่ใน[รุ่นล่าสุด](https://github.com/goragodwiriya/blushell/releases/latest) ตรวจไฟล์ที่ดาวน์โหลดได้ด้วย `sha256sum -c SHA256SUMS --ignore-missing`

**Ubuntu 22.04+ และ Debian 12+ (x86-64)**

```sh
wget https://github.com/goragodwiriya/blushell/releases/latest/download/blushell_amd64.deb
sudo apt install ./blushell_amd64.deb
```

เปิดจากเมนูแอปหรือสั่ง `blushell` ถอนการติดตั้งด้วย `sudo apt remove blushell`

**Linux อื่น ๆ (x86-64)** ดาวน์โหลด `blushell_linux_amd64.tar.gz` แตกไฟล์แล้วเปิด `blushell/blushell` ต้องติดตั้ง GTK 3 และ WebKitGTK 4.1 ของระบบก่อน

**Windows 10/11 (x64)** ดาวน์โหลด `BluShell_windows_amd64.zip` แตกไฟล์แล้วเปิด `BluShell.exe` ต้องมี Microsoft Edge WebView2 Runtime ซึ่งมีใน Windows 11 อยู่แล้ว ไฟล์ยังไม่ได้ลงลายเซ็นดิจิทัล และรุ่น Windows ยังไม่ได้ทดสอบบนเครื่องจริงทุกส่วน

## เริ่มใช้งาน

1. กด **เพิ่มเซิร์ฟเวอร์** ใส่ที่อยู่ พอร์ต และผู้ใช้ SSH แล้วกด **ตรวจสอบ SSH**
2. เทียบลายนิ้วมือ SHA256 กับค่าจริงของเครื่องก่อนยืนยัน ถ้า `known_hosts` หรือ PuTTY มีกุญแจของเครื่องนี้ แอปจะเทียบให้
3. เลือกไฟล์กุญแจหรือใช้รหัสผ่าน แล้วกด **เชื่อมต่อ**

มีเครื่องใน `~/.ssh/config` หรือ PuTTY อยู่แล้ว ให้กด **นำเข้า** ข้างหัวข้อเซิร์ฟเวอร์ของฉัน รายละเอียดของทุกหน้าอยู่ใน[คู่มือการใช้งาน](docs/manual.md)

## ความปลอดภัยและข้อมูลที่เก็บ

- ปักลายนิ้วมือ Host Key ของทุกเครื่องและ Jump host ถ้ากุญแจของเครื่องเปลี่ยนจะไม่เชื่อมต่อ
- รหัสผ่าน รหัสของกุญแจ และคำตอบ OTP อยู่ในหน่วยความจำเท่านั้น ไม่บันทึกลงดิสก์ และแอปไม่คัดลอกเนื้อกุญแจ
- งานที่เปลี่ยนระบบแสดงคำสั่งให้ตรวจก่อนเรียกใช้ และใช้ sudo เฉพาะเมื่อเลือก
- Terminal ไม่ยอมให้เครื่องปลายทางเขียนคลิปบอร์ด (OSC 52) และถามก่อนวางข้อความหลายบรรทัด
- รายการเครื่องเก็บใน `~/.config/BluShell/` บน Linux และ `%AppData%\BluShell\` บน Windows เป็นข้อความธรรมดา มีที่อยู่ ผู้ใช้ ลายนิ้วมือ ตัวเลือก และตำแหน่งไฟล์กุญแจ

**ย้ายจาก BluPanel Desktop** BluShell คือชื่อใหม่ของ BluPanel Desktop ตั้งแต่รุ่น 0.22 เมื่อเปิดครั้งแรก แอปย้ายโฟลเดอร์ `BluPanelDesktop` ในโฟลเดอร์ตั้งค่าเป็น `BluShell` ให้เอง รายการเครื่องและตำแหน่งกุญแจจึงอยู่ครบ ธีมและขนาดตัวอักษรของ Terminal อาจกลับเป็นค่าเริ่มต้นหนึ่งครั้ง เว็บที่สร้างจากหน้าโฮสติ้งของรุ่นเดิมยังจัดการได้ตามปกติ

## สร้างจากซอร์สและทดสอบ

ใช้ Go 1.26 ขึ้นไป บน Linux ต้องมีชุดพัฒนา GTK 3 และ WebKitGTK 4.1 (`libgtk-3-dev libwebkit2gtk-4.1-dev` บน Debian/Ubuntu), pkg-config และ C compiler ใช้ Node.js ตรวจ JavaScript และ dpkg-dev สร้างไฟล์ .deb

```sh
make test      # go test, go vet และตรวจไวยากรณ์ JavaScript
make linux     # dist/blushell
make windows   # dist/BluShell.exe
make deb       # dist/blushell_amd64.deb
make release   # .deb, .tar.gz, .zip และ SHA256SUMS ใน dist/
```

ชุดทดสอบเพิ่มเติมทำงานด้วยบัญชีธรรมดาและไม่แตะบริการของเครื่อง

```sh
sh tests/openssh.sh          # SSH, SFTP, Terminal, Port forwarding, Jump host และ sudo กับ sshd ชั่วคราวบน 127.0.0.1
sh tests/customer-source.sh  # อ่านข้อมูลลูกค้าจากฐาน sqlite3 ชั่วคราว
sh tests/mariadb.sh          # MariaDB ชั่วคราวผ่าน socket ส่วนตัว ข้ามเมื่อไม่มี mariadbd
node tests/ui.cjs            # UI ใน Chrome กับ bridge จำลอง ระบุ CHROME และ PUPPETEER_CORE ได้
node tests/screenshots.cjs   # ถ่ายภาพหน้าจอใน docs/ ใหม่
```

`tests/openssh.sh` ต้องมี Python 3, ssh-keygen และ `/usr/sbin/sshd` ถ้ามี puttygen จะทดสอบกุญแจ `.ppk` ด้วย การถาม OTP ทดสอบกับ SSH จำลองใน `go test` กุญแจใน `testdata/keys` เป็นกุญแจสำหรับทดสอบเท่านั้น

**ออกรุ่นใหม่** แก้เลขรุ่นใน `main.go` (`const version`) และท้ายแถบข้างใน `ui/index.html` ให้ตรงกัน (`go test` ตรวจให้) commit แล้ว push tag เช่น `v0.22.0` GitHub Actions จะทดสอบ สร้างไฟล์บน Ubuntu 22.04 และสร้าง Release ให้ เว็บไซต์อยู่ในโฟลเดอร์ `docs/`

## สัญญาอนุญาต

[MIT](LICENSE) © 2026 Goragod Wiriya

BluShell ใช้ [Wails](https://wails.io), [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto), [pkg/sftp](https://github.com/pkg/sftp), [xterm.js](https://xtermjs.org) 6.0.0, [CodeMirror](https://codemirror.net/5/) 5.65.20 และ [jsdiff](https://github.com/kpdecker/jsdiff) 8.0.4 ใบอนุญาตของทุกส่วนที่รวมอยู่ในโปรแกรมอยู่ในไฟล์ `THIRD_PARTY_NOTICES.txt` ที่มากับไฟล์ติดตั้ง (สร้างด้วย `make notices`)
