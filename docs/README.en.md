# BluPanel Desktop 0.21.0

A standalone Thai desktop UI for Linux and Windows. Go and Wails manage one Linux server over SSH and monitor up to three more. No remote agent, PHP or web panel installation is required.

[Hosting](hosting.png) · [Tools](tools.png) · [Terminal](terminal.png) · [User directory](users.png) · [Overview](overview.png) · [Logs](logs.png) · [Health](health.png) · [Databases](database.png)

## Back and forward

Use the top-left **← ย้อนกลับ** and **→** buttons or **Alt+Left** and **Alt+Right** to revisit views, including services, processes, accounts, hosting categories, SFTP folders and open terminal tabs. In expanded terminal mode these buttons move to the toolbar.

- Returning from the terminal restores the originating view with its search, filters, selection and scroll position. Going forward to an existing terminal tab never reruns the command. Closing the active tab returns to the previous view when available.
- Use **ย้อนกลับ** in command previews to edit the prefilled form or revisit the action menu. **ปิด** dismisses the workflow.
- The app keeps up to 60 navigation steps in memory and clears them on host switch or disconnect. Changing SFTP directories rereads the listing. For fresh account or hosting data choose **รีเฟรช** or **อ่านข้อมูล** respectively.

## Connecting

Without a connection the app shows a start page and the saved servers. There is no sample profile or sample data. The health, accounts, databases, SFTP, log and terminal tabs appear after connecting. The tools and hosting views still preview commands beforehand.

1. Open `dist/BluPanelDesktop` on x86-64 Linux with GTK 3 and WebKitGTK 4.1, or `dist/BluPanelDesktop.exe` on Windows x64 with WebView2. The Windows binary is unsigned and has not been run on Windows.
2. Select **เพิ่มเซิร์ฟเวอร์**, enter host, SSH port and username and select **ตรวจสอบ SSH**. Compare the SHA256 fingerprint with a trusted provider or console value. When `~/.ssh/known_hosts` or PuTTY's host key cache holds a key for the address, the app compares it: a match needs no second confirmation, while a different stored key shows a red warning to check with the administrator before confirming. Like OpenSSH, the app asks for a key type this computer already trusts, and the profile remembers the key type. Investigate any mismatch before removing and recreating the profile.
3. Select an OpenSSH, PEM or PuTTY (`.ppk` version 2 or 3) private key. The file chooser opens in the folder of the last selected key, or `~/.ssh`, and shows hidden files. Click **เชื่อมต่อ**. For an encrypted key the app first asks the running agent: SSH_AUTH_SOCK on Linux, and OpenSSH Authentication Agent or Pageant 0.75 or later on Windows. If the agent already holds the key, it connects without a prompt. Otherwise a **รหัสผ่านของกุญแจ** (key passphrase) field appears; enter it and connect again. The passphrase only decrypts the key locally. It is never sent to the server or written to disk, and is asked for again at every login. Legacy encrypted PEM files without an embedded public key need a matching .pub file to be used through an agent. Re-save `.ppk` files encrypted with Argon2d (not the PuTTYgen default) as Argon2id in PuTTYgen first. DSA and Ed448 keys are not supported. If the host accepts SSH password authentication, choose **รหัสผ่านบัญชี SSH** to use it instead. Password login also answers keyboard-interactive password prompts (PAM servers with PasswordAuthentication off). It never answers other questions such as one-time codes with the password: those are shown to you, see two-factor authentication below. Authentication material stays in memory for new connections to this server until switching hosts, disconnecting or closing the app.
4. Select **เปิด Terminal โดยตรง** for a shell without the dashboard. The profile remembers the startup mode and authentication method. Enter the SSH account password each time you sign in with a password. With profile and key location recall enabled, click a saved server to connect. Select **•••** to change files, opt out of key location recall or remove the profile. Removing a profile leaves the key file intact.
5. On first launch the app imports existing WebView profiles. It stores profile metadata and customer tags in BluPanelDesktop/profiles.json and key paths under key-paths in the OS user configuration directory. These are plain text. The app does not copy private key contents or persist passwords. Saving a password profile removes the previously saved key path for that profile. Select a file again if the path was never saved or moved.

### Importing from SSH config or PuTTY

Select **นำเข้า** beside the server list heading, or **นำเข้าจาก SSH config / PuTTY** on the start page. The app reads `~/.ssh/config` (with Include files) and PuTTY saved sessions, from the registry on Windows and `~/.putty` on Linux. It contacts no server and copies no key contents.

- From SSH config: each `Host` without wildcards takes HostName, User, Port, IdentityFile and ProxyJump by OpenSSH rules, first value wins and `Host *` supplies defaults. Without User it uses this computer's username; without IdentityFile the first of `id_ed25519`, `id_ecdsa` or `id_rsa` that exists. `Match` blocks are skipped except `Match all`.
- From PuTTY: host name, port, user and `.ppk` key file of SSH sessions. Sessions without a user name (where PuTTY asks "login as") must be added by hand. PuTTY proxy settings are not imported.
- Likely servers are pre-ticked. `git` accounts such as github.com, ProxyCommand hosts and PuTTY proxies are not. Multi-hop jump chains cannot be imported. Servers already in the list are skipped.

Imported servers appear marked **รอยืนยัน Host Key** (host key pending). Click one to check its fingerprint and log in for the first time through the add-server steps. The key file from the original settings is preselected and moves to the pinned profile after a successful login. Until then the server cannot be watched in the multi-server view.

### Connecting through a jump host

Enter **Jump host** as `user@host:port`, like OpenSSH `ProxyJump`, for servers reachable only through a bastion. Without a user it uses the server's user; without a port, 22.

1. **ตรวจสอบ SSH** reads the jump host's fingerprint for you to confirm.
2. Choose the key or password and select **ตรวจสอบผ่าน Jump host**. The app logs in to the jump host and reads the server's fingerprint through it.
3. Confirm the server's fingerprint and select **เชื่อมต่อ**.

Both hosts are pinned separately in the profile. The dashboard, terminals, SFTP, the transfer queue, port forwarding and multi-server watches all run through the jump host. The session with the server is encrypted end to end; the jump host only relays encrypted data. The jump host needs `AllowTcpForwarding`, and `PermitOpen` must allow the destination. The same key or password logs in to both hosts, so a password also reaches the jump host: prefer a key when someone else runs the jump host. One hop only.

### Two-factor authentication (MFA/OTP)

When a server asks for more during a keyboard-interactive login, such as Google Authenticator through PAM, Duo, or `AuthenticationMethods publickey,keyboard-interactive`, the app opens **เซิร์ฟเวอร์ขอยืนยันตัวตนเพิ่ม** (the server asks for more). It shows the account and host that ask, and the server's message and questions as sent. Enter the answers and select **ส่ง** (send), or select **ยกเลิก** (cancel) or press Esc to cancel the login. Questions the server marks as hidden use a password field; others, such as Duo's options, show what you type.

- Password login: the app answers the first password question itself and asks only for the rest, such as the one-time code. A second password question means the password was wrong, so you type it rather than the app sending it again. Questions that mention one-time, OTP, token, code or new are never answered with the account password.
- Key login: servers that require a key and a code ask for the code after accepting the key. If the server refuses the key but allows keyboard-interactive, it may ask for the account password in this dialog, as with PuTTY. Answer or cancel.
- A mistyped code can be entered three times per login, like OpenSSH `NumberOfPasswordPrompts`. A question left unanswered for three minutes cancels the login; the server usually ends it sooner, after its `LoginGraceTime`.
- Messages without questions, such as a push notification having been sent, appear in the notice bar at the top.
- Answers go to the server once. They are never written to disk or kept for reuse.

A one-time code cannot be reused, so a server logged in to with answers shares that one connection, like OpenSSH `ControlMaster`. The dashboard, every terminal tab, SFTP, the transfer queue, the editor, logs and port forwarding open without asking again. Each part still closes or times out on its own without affecting the others. Before opening a new part the app checks that the connection still answers. If it is gone, the open parts end together and the next use asks for a new code. Cancel at that point and you need to select the server from the list to connect again.

The multi-server view never opens the dialog, so servers that require a code cannot be watched there. A server behind a jump host that asks for a code asks twice while adding the server: once to read the fingerprint through the jump host and once to connect. If the server refuses a reused code (the Google Authenticator default), wait for the next one.

## Multi-server dashboard

[Four-server example](fleet.png)

1. Open **ภาพรวมหลายเครื่อง** in the sidebar. The overview reuses the main dashboard’s current or paused readings. When disconnected or in a direct Terminal session it starts with just the saved profiles. A paused dashboard stays paused.
2. Search for a previously verified profile and click **ติดตาม**. Choose a private key each time (for an encrypted key the agent does not hold, fill in **รหัสผ่านของกุญแจ** before choosing it) or enter the SSH account password. This view neither reads nor changes saved key paths and never saves passwords to disk.
3. Monitor up to three additional servers, for a total of four with a main dashboard. Each additional server uses one read-only SSH monitoring connection. Opening the overview alone starts no additional connections. Watches do not open Terminal or SFTP sessions or request process lists.
4. Each watch waits five seconds after its previous result to sample CPU, RAM, disk I/O and network rates. Root filesystem usage and systemd services refresh about every 30 seconds. CPU and rates require two samples. A dash indicates missing data. Hover over the failed service count for names.
5. On failure the card retains the last readings, timestamp and error. Click **ลองอีกครั้ง** to reconnect. Stop one watch with **หยุด** or all with **หยุดทุกเครื่องเสริม**. Back, Esc or Alt+Left closes the additional connections and returns to the main workspace with its tabs intact.

## Hosting

Open **โฮสติ้ง** to search 90 operations in 11 categories. Select a category and press **อ่านข้อมูล** for a single SSH inventory request. Click a linked name for prefilled actions. Verify the host and preview before **เรียกคำสั่ง**. Read again after completion. A diamond marks operations that may change data or configuration.

- **Websites and PHP** create static, PHP-FPM or loopback HTTP proxy sites, add aliases, change PHP version or upstream port, enable and disable Desktop virtual hosts. The script tests configuration before reload and restores files or links on validation or reload failure. It uses port 80, Debian/Ubuntu sites-available and sites-enabled, an existing Linux user and `/var/www/blu-<domain>/public`. Select an installed PHP-FPM version. The shared system pool and version-wide settings suit mutually trusted sites.
- **Customers and quotas** show BluHost limits, expiry and SFTP status. Linux account actions operate separately. A nologin user still requires suitable SSH policy for SFTP and directory isolation.
- **DNS and SSL** review records, check and reload BIND, add or remove individual A/AAAA records via nsupdate -l where local dynamic updates are enabled. Verify DNS and web configuration before using system Certbot for HTTPS.
- **Databases and mail** inspect or create MariaDB/PostgreSQL databases and grant or revoke MariaDB privileges for existing localhost accounts. Inspect Postfix queues, hold, release or retry a single item, check Dovecot quotas and validate Rspamd.
- **Backups** create directory or database backups under the remote SSH user’s `~/blu-backups`. Restore trusted archives into a new directory or database after SHA256 verification. Database tools must support login for this account without embedded passwords. Open a backup in SFTP to download it.
- **Security, traffic, logs and system jobs** inspect SSH, UFW, Fail2ban, daily traffic, audit events and logs. Monitor services, edit Cron and manage packages.

Hosting uses Bash and installed server tools. Optional sudo runs the entire previewed script. With permission and sqlite3 or Python 3, the app reads `/var/lib/phpcp/panel.db` in read-only mode. Tables show up to 500 rows per category. System commands remain available without the database. Actions neither sync to BluHost nor call its agent. Panel-specific functions including hosting plans, virtual mailbox creation and offsite backup policy require separate management.

## Available SSH tasks

Open **เครื่องมือ** before connecting to preview commands. When connected in dashboard mode the first visit checks dependencies with `command -v`. Direct terminal mode checks only on **ตรวจคำสั่งใน PATH**. The 29 tasks show command availability in the SSH account’s environment. Actual use depends on program versions, running services and permissions.

| View | Supported tasks |
|---|---|
| Overview → service name | Show status, recent or streaming logs, start, stop, restart, reload, enable or disable a systemd unit at boot |
| Overview → processes | Inspect a PID and send SIGTERM. Recheck the PID before confirming |
| Accounts | Review Linux and hosting accounts, create a Linux user, inspect groups, password age and Cron, change, lock or unlock passwords |
| Tools → system and networking | CPU, RAM, disks, inodes, time, top, IP addresses, routes, traffic counters and UFW status |
| Tools → services and schedules | Check failed services, follow the journal, list sessions, login history and timers, view or edit Cron, list available apt/dnf updates |
| Tools → web, databases and containers | Find runtimes including PHP, Node.js, Python, Go, Java, .NET, Ruby and Rust, check Nginx/Apache and certificates, open MariaDB/psql, list Docker/Podman containers |
| SFTP | Browse directories, preview up to 256 KiB of UTF-8, edit in the app or with vi, create folders, rename, chmod and remove individual files, links or empty folders; upload and download many files or whole folders through a background queue |
| Databases | Browse MariaDB/MySQL databases, tables, rows and structure with BluHost owners, run read-only SQL or confirmed changes, and back up a database |
| Health | Check disks, memory, load, failed units, web configuration, certificates, updates, the firewall and web scanners, with fix buttons that preview each command |
| Logs | Read the whole systemd journal or one unit, kernel messages, BluHost customers’ site and PHP logs and files in /var/log, filter by level and text, follow new lines and save to a file |
| Port forwarding (ส่งต่อพอร์ต) | Local (-L), remote (-R) and SOCKS5 (-D) forwarding over SSH, optionally saved in the profile to open at every login |
| Terminal | Run arbitrary commands and interactive programs available to your account, including tasks without a UI shortcut |

Review the host and command before clicking **เรียกคำสั่ง** to open a dedicated tab. Selected actions offer optional sudo. Respond to remote prompts in the terminal. Typed commands run directly and can modify the server. SFTP must be enabled remotely. Ordinary SFTP operations have a two-minute deadline. Uploads and downloads run in the background queue described below. Large folders render 1,000 rows at a time and list at most the first 20,000 entries.

## Uploads and downloads (transfer queue)

Covers everyday PSCP/PSFTP or WinSCP transfers. Every transfer joins a background queue, so the app's buttons never wait: browse, edit files or use terminals meanwhile.

- **อัปโหลดไฟล์** sends several files at once; **อัปโหลดโฟลเดอร์** sends a whole folder with its subfolders, empty ones included. The destination is the folder on screen.
- Drag files or folders from this computer onto the window while **ไฟล์ SFTP** is open. The app lists them with the destination and asks before starting. Local paths stay in the Go side of the app; the page sees only names.
- Tick the boxes beside names to select several files or folders, then **ดาวน์โหลดที่เลือก** to choose a destination folder on this computer. Folders download whole. **จัดการ → ดาวน์โหลด** on a single file lets you name the saved file.
- **ถ้ามีชื่อซ้ำ** defaults to **ข้าม** (skip): existing files are left alone. **เขียนทับ (คงสิทธิ์เดิม)** replaces them. A replaced file keeps its permissions and, on the server, its owner and group when this account may set them. The choice applies to the next transfer only, then returns to skip so nothing is overwritten by accident.
- The **งานโอนไฟล์** panel shows progress, size, file count, speed, time left, the current file, and skipped or failed items with reasons. **ยกเลิก** stops a queued or running transfer. The **ไฟล์ SFTP** tab shows how many are unfinished. An upload into the open folder refreshes the listing when it ends.

Transfers run one at a time, in order, over their own SFTP connection, separate from the dashboard, terminals, the SFTP browser and port forwarding, so nothing else slows down. Uploads keep several writes in flight, so latency does not throttle them. Transfers have no deadline. If the connection drops mid-transfer the app reconnects and retries that file once. Every file is written under a hidden temporary name in the destination folder (`.blupanel-….part`) and then moved into place, so a half-written file never replaces a good one. Cancelling or a failed transfer removes the temporary file; one is left only if the app is killed mid-transfer. Links and special files inside uploaded or downloaded folders are skipped and listed in the details. One transfer accepts up to 50,000 items. Switching hosts, disconnecting or closing the app cancels unfinished transfers, after a confirmation while any remain.

## File and configuration editor

[Editor](editor.png) · [Change review](editor-diff.png)

1. In **ไฟล์ SFTP**, select **แก้ไข** beside a file or use **ไฟล์ตั้งค่า** to open common Debian/Ubuntu paths for Nginx, Apache, PHP, SSH, BIND and databases. Some shortcuts open folders to let you choose a version or site. Hosting also links to Desktop-managed virtual hosts and the selected PHP-FPM version’s `php.ini`.
2. Use Ctrl+F and Enter or Shift+Enter to search, Ctrl+Z to undo and Ctrl+Y to redo. The editor shows line numbers and highlights supported file types. **Ctrl+S** opens a review. Check the host, path and changes before clicking **ยืนยันบันทึก**. Esc or Alt+Left returns to the draft. Leaving the editor with changes requires confirmation.
3. If the source changed since opening, the editor stops the save and keeps your draft open. Copy any edits you need before clicking **อ่านใหม่** to reload. After a connection error during save, reread the file to check whether the rename took effect.
4. To restore, open the same path, choose a version, click **ดูสำเนา**, review and confirm. The app keeps the ten latest pre-save texts across all files in memory. Switching connections, disconnecting or quitting clears them. Keep independent backups of important files.
5. For recognized paths, use the Nginx, Apache, SSH, BIND or PHP-FPM check button after saving. Review and confirm the command in Terminal. Checks cover the configuration the service reads from disk, which can exclude disabled sites. Reload services separately.

The editor accepts regular UTF-8 files up to 512 KiB without NULs, symlinks or special mode bits. It preserves the UTF-8 BOM and consistent LF or CRLF endings. The 256 KiB preview and vi remain separate options.

Saving requires write access to the file and its parent directory, as the SSH account or as root through sudo (next section), plus `posix-rename@openssh.com`. The app checks the staged content, owner, group and mode and rechecks the original before replacement. Other writers are not locked out. Avoid simultaneous edits and directories writable by untrusted users. Replacement changes the inode and does not preserve hard links, ACLs or extended attributes. An interrupted connection may leave a temporary `.blu-edit-*` folder on the server.

### Editing root's files with sudo

Most configuration files under `/etc` belong to root: an ordinary SSH account can read them but not save them. The app therefore opens a second SFTP session as root on the same connection, by running the server's own `sftp-server` through `sudo`, like WinSCP's sudo mode.

- Tick **sudo** in the file page toolbar to browse, edit, rename, change modes, create folders and delete as root. The path bar and the switch turn orange while sudo is on. **Home** still opens the SSH account's home.
- You need not turn it on in advance. Opening a folder or file the account cannot read, or saving a file it cannot write, asks whether to continue with sudo. In the editor the draft and its review stay: the same text is saved as root, still checked against the version you opened.
- When sudo needs a password, the **รหัสผ่าน sudo** (sudo password) dialog asks for it, as many times as sudo allows (usually three). The app sends it only when sudo asks, never stores it, and never substitutes the login password. Accounts with NOPASSWD are not asked.
- Saving with sudo keeps the file's owner, group and mode: root's files stay root's.
- The password is asked once per sudo session. Root access lasts until you untick sudo, switch servers or disconnect. Unticking ends the root SFTP session at once and, from a folder only root can read, returns home.
- The server logs the sudo command in sudo's log, and sftp-server runs with `-l INFO`, so it logs each open, write, rename and removal to syslog (for example `/var/log/auth.log`).
- Uploads and downloads in the transfer queue still use the SSH account's permissions.
- It needs `sudo` and OpenSSH `sftp-server` in the standard Debian/Ubuntu, RHEL or Alpine locations, and the account must be allowed to run `sh` through sudo. Servers with `requiretty`, or sudo limited to specific commands, show the reason instead.

## Server health

[Health view](health.png)

The **ตรวจสุขภาพ** (health) tab checks the server the first time it opens and keeps the result until **ตรวจอีกครั้ง** (check again) or another server. Findings are ordered critical, warning, advice and passed, and the tab shows the number of critical and warning findings. Each finding gives the cause, evidence from the server and fix buttons.

| Group | Check | Threshold |
| --- | --- | --- |
| System | Disk space and inodes on every mount | 80% warning, 90% critical |
| System | Available memory and swap | below 10% warning, below 5% critical · swap 80% warning |
| System | 15-minute load average per vCPU | 1× warning, 2× critical |
| System | OOM kills in 24 hours, pending reboot, NTP sync, a journal over 2 GiB | |
| Services | Failed systemd units with their last 4 log lines | critical |
| Web | Nginx and Apache configuration (`nginx -t`, `configtest`) | a failure is critical |
| Web | Certificate expiry in `/etc/letsencrypt/live` | under 21 days warning, under 7 days or expired critical |
| Security | Package and security updates, UFW, Fail2ban, root SSH login with a password | |
| Security | Addresses with at least 100 responses of 401, 403, 404 or 444 in the last 5,000 lines of the Nginx, Apache and BluHost customer access logs | warning |

There are three kinds of fix. Fixed commands, such as restarting a unit, `certbot renew --dry-run`, listing the largest folders, vacuuming the journal, installing updates or blocking an address with UFW, open the usual command dialog: review the command and press **เรียกคำสั่ง** (run) first, and the output appears in a terminal tab. Red buttons change the system. **เปิดใน Log** and **แก้ไข sshd_config** open the log viewer or the file editor at that place.

The check is read-only and uses the log viewer's connection. Fix commands come from a fixed set and every target is validated: a unit name, a mount point, or an address that must be public, so private, loopback or malformed addresses cannot be blocked. Before blocking, make sure the address is not a CDN, a proxy or your own. The block button appears only while UFW is active. Allow the SSH port before enabling UFW, and confirm your key works before disabling password login.

Web configuration, certificates, SSH settings, UFW status and customer access logs need root. With another account tick **sudo**, which uses `sudo -n` as in the log viewer. The page lists the checks it skipped. For accounts other than root the command dialog offers **ใช้ sudo บนเครื่องปลายทาง** (use sudo), ticked already when the check used sudo.

## Databases

[Database view](database.png)

The **ฐานข้อมูล** (databases) tab works with MariaDB and MySQL through the server's own `mariadb` or `mysql` client. No database port or extra software is needed.

1. The list on the left shows every database with its tables, size and the BluHost customer who owns it (read from `/var/lib/phpcp/panel.db`). System schemas come last. The overview also lists database accounts and their customers. Click an @localhost account to see its grants.
2. Pick a database to see its tables, type, engine, estimated rows, size and last update. The buttons above reuse the hosting tasks **สำรอง MariaDB พร้อม SHA256** (backup with checksum to `~/blu-backups`), **ตรวจตาราง** (check tables) and **ให้สิทธิ์บัญชี** (grant), each previewed before it runs.
3. Pick a table to page through its **ข้อมูล** (rows), 100 at a time. Click a column header to sort, or save the page as CSV. Text over 2,000 characters is cut, and binary values show their first 48 bytes in hex. **โครงสร้าง** (structure) shows columns, indexes and the `CREATE TABLE` statement.
4. **SQL** runs up to 50 statements, with Ctrl+Enter. Each statement shows its own results (up to 1,000 rows) or the rows it changed. Statements after a failure do not run. The SQL text stays in memory until you disconnect and is never written to disk.

The SQL console is read-only by default. It accepts only SELECT, SHOW, DESCRIBE, EXPLAIN, WITH, VALUES, TABLE, HELP and USE, refuses `INTO OUTFILE` and executable `/*! */` comments, and runs in a `READ ONLY` session as a second guard. To change data tick **อนุญาตให้แก้ไขข้อมูล** (allow changes). The app then asks you to confirm the SQL and enables `sql_safe_updates`, so UPDATE and DELETE need a key in WHERE or a LIMIT. `DELIMITER` is not supported; create procedures and triggers in the terminal.

SQL is sent base64-encoded on stdin to `mariadb --binary-mode`, so client commands such as `\!`, `system` and `source` do not run, and `LOCAL INFILE` is off. Results are read as XML, which tells NULL apart from the text "NULL". Each statement stops after 25 seconds and the whole result is capped at 8 MiB. It uses the log viewer's SSH connection. As root the app connects over unix_socket, then tries `/etc/mysql/debian.cnf`. With another account tick **sudo** (`sudo -n`) or set up that account's `~/.my.cnf`.

## Log viewer

[Log viewer](logs.png)

1. Open the **Log** tab. The app immediately reads the latest 500 systemd journal entries from the past hour. Choose the **แหล่ง** (source): Journal, Kernel or **ไฟล์ /var/log**. Narrow by unit such as `nginx` or `php8.3-fpm.service`, time range, level and up to 5,000 lines. Changing an option rereads at once. On the overview, select a service name and choose **เปิดในหน้า Log**.
2. Type in **กรองข้อความ** to highlight text in the loaded lines. Clear **เฉพาะบรรทัดที่ตรง** to keep surrounding lines visible. Journal levels come from the PRIORITY field. For text files the app guesses a level from words such as error, warning and notice, only for coloring and filtering.
3. Select **ติดตาม** to read new lines every 2 seconds. The journal resumes after the last cursor and files after the last byte offset. When a file is rotated or truncated, the app inserts a separator and reads the new file from its start. An unfinished last line appears dimmed until complete. Following stops on leaving the Log view or losing the connection. `.gz` archives can be read but not followed.
4. **BluHost customer logs**: choose the **เว็บของ BluHost** source, then a **ลูกค้า** (customer) and a **Log ของเว็บ** (site log). Or open them from the hosting view (select a BluHost domain and choose **ดู Log ของเว็บนี้**, or select a customer and choose **ดู Log ของลูกค้า**) and from a customer’s details in the accounts view. Each site has its own access and error log. PHP error and slow logs belong to the whole account per PHP version, because one customer’s sites share a pool. Rotated files appear as copies.
5. **บันทึกเป็นไฟล์** writes the lines that match the current filters to a new local file. **ล้าง** clears the screen and keeps following from the same position. Up to 5,000 lines stay in memory and are discarded on host switch or disconnect.

The log viewer only reads, over one additional SSH connection, so it never delays the dashboard and also works in direct Terminal mode. Commands are built from validated options only. Only regular files below /var/log, at most four levels deep, are offered; symbolic links are not followed and binary files such as wtmp, btmp and journal files are skipped. Each read covers at most the last 2 MiB of a file, lines over 4 KiB are cut and terminal control sequences are removed before display. Journal times use the administrator’s local time zone.

BluHost keeps website logs inside the customer’s home, not in /var/log: `<home>/logs/<domain>/` in the cPanel layout, `<home>/domains/<domain>/logs/` in the phpcp layout, and PHP-FPM logs at `<home>/logs/php-<version>-error.log` and `-slow.log`. The app reads sites and owners from `/var/lib/phpcp/panel.db` read-only, finds each home with `getent passwd` and checks both layouts, so it needs neither the `users_dir` setting nor each account’s layout. Only those log names can be opened. Because customers own these folders, the app opens each file once and confirms it is still a regular file of the same name, never a link. BluHost log folders are mode 0750 for the customer and panel.db is usually root-only, so **sudo** is normally required; toggling it reloads the list. The panel’s own logs live in `/var/log/phpcp` and open from the **ไฟล์ /var/log** source.

Accounts outside the adm or systemd-journal groups may see only their own messages; any journalctl hint appears in the status line. The **sudo** option runs `sudo -n`, so the account needs passwordless sudo. Otherwise use **ติดตาม Log** in the tools view or the terminal instead.

## Port forwarding (SSH tunnels)

This replaces PuTTY's Tunnels panel and `ssh -L`, `-R` and `-D`. Open the **ส่งต่อพอร์ต** tab after connecting, in either dashboard or direct terminal mode.

1. Choose a type.
   - **Local (-L)** listens on 127.0.0.1 on this computer; the server connects onwards to the destination. Destination `127.0.0.1` means the server itself, for example a MariaDB that listens only locally, for HeidiSQL or DBeaver here. Any host the server can reach works too.
   - **Remote (-R)** listens on 127.0.0.1 on the server; this computer connects onwards. Destination `127.0.0.1` means this computer, for example to let the server reach a development site running here.
   - **Dynamic (-D)** runs a SOCKS5 proxy on this computer. Point a browser or tool at it and every connection leaves from the server, with names resolved there. Only CONNECT without authentication is supported.
2. Enter the **source port**, or leave it empty for a free port chosen by the system, then the destination and its port, or click a common preset such as MariaDB / MySQL 3306. Click **เปิด Port forwarding**.
3. The table shows the address to connect to, the state, open and total connections, and bytes sent and received. **คัดลอกที่อยู่** copies the address. When the server refuses a destination, for example with `AllowTcpForwarding no` or `PermitOpen`, the tunnel stays open and shows the latest reason under its state.
4. Tick **จำในโปรไฟล์** to open that tunnel automatically at every login to this server, like tunnels saved in a PuTTY session. When a saved tunnel cannot open, the app says so and the table shows why. **ลบ** removes it from the profile.

All tunnels share one SSH connection separate from the dashboard, terminals and SFTP, so pausing or closing those leaves forwards alone. If that connection drops, every tunnel stops and frees its port; **เปิด** reconnects. Switching hosts, disconnecting or closing the app closes all tunnels, after a confirmation while any is open. Ports listen on 127.0.0.1 only, never on the network, but other users of the same computer can connect to them, and other users of the server can connect to remote ports. Do not leave tunnels open to services without authentication. Up to 20 tunnels with 256 simultaneous connections each. Ports below 1024 on Linux need administrator rights.

## Using the SSH terminal

Select **Terminal** from the dashboard or open directly to bypass Linux reporting. The remote server must allow a PTY. Use **+ Shell** to add tabs and **ขยาย** for a larger view. Try `top` and press `q` to quit. Ctrl+Shift+C and Ctrl+Shift+V copy and paste. Multiline pastes require confirmation.

Each tab and SFTP use SSH connections independent of the dashboard, except on servers that ask for a one-time code, which share one connection. Shells remain open while changing views or pausing monitoring. Terminal and SFTP work on the main server only. Switching hosts, disconnecting or closing the app closes all tabs and may lose unsaved work. Every connection sends a keepalive every 30 seconds, like OpenSSH `ServerAliveInterval 30`, so NAT and firewalls do not drop idle sessions, and a dead link ends the tab within about two minutes instead of hanging. The terminal ignores OSC 8 links and remote clipboard writes (OSC 52). The dashboard samples every second only on the overview or the multi-server view, every 5 seconds on other views and every 15 seconds while minimized. Two-factor logins work as described above. `.ppk` keys, Pageant, PuTTY sessions and PuTTY's host key cache work directly, as do jump hosts, as described under connecting above. Port forwarding is in the **ส่งต่อพอร์ต** tab. Serial and Telnet are unavailable.

### Colors, shell history and editing

**สีอัตโนมัติ** uses a dark palette and highlights common prompts, command names and status words such as ERROR, WARNING, OK and INFO. Choose **พื้นสว่าง** for a light background or **ANSI เท่านั้น** to disable automatic highlighting. The desktop remembers the theme. Additional colors apply to unstyled text in the normal screen without modifying SSH data.

| Shortcut | Behavior |
|---|---|
| ↑ / ↓ | Recall previous or next commands at the shell prompt |
| Ctrl+R | Search history backwards. In Bash, type a fragment and repeat Ctrl+R to find earlier matches |
| Ctrl+C | Copy a selection. Without a selection send Ctrl+C to the remote application |
| Ctrl+V | Paste on the normal screen. The alternate screen forwards this key to applications such as vi |
| Ctrl+Shift+C / Ctrl+Shift+V | Copy or paste from the desktop clipboard, including on the alternate screen |
| Ctrl+Shift+E | Open **ร่างคำสั่ง** with the selection. Edit using standard Ctrl+A/X/C/V/Z shortcuts |
| Ctrl+Shift+F | Search the tab's text, see below |
| Ctrl+Shift++ / Ctrl+Shift+- / Ctrl+Shift+0 | Larger, smaller or default text size; Ctrl+mouse wheel also works |
| Enter in an ended tab | Open a new shell in the same tab |

History controls use the remote shell and depend on its configuration. The desktop does not record a local keystroke history. **วางใน Terminal** pastes without adding Enter. Confirm multiline or control-character pastes because they may run commands immediately. Closing the editor clears the draft.

### Search, text size, saving and reconnecting

- **ค้นหา** (Ctrl+Shift+F) searches the open tab's text, the 5,000-line scrollback and the screen, not the shell's command history. It starts at the newest match at the bottom. Enter or ↑ moves up, Shift+Enter or ↓ moves down, wrapping at either end. The match is selected, so Ctrl+C copies it. Tick **Aa** to match case. Long lines that the terminal wrapped still match. Selected text becomes the search term when the bar opens. Esc closes it.
- **ตัวอักษร − 14 +** at the bottom sets the text size from 9 to 28 for every tab at once. The desktop remembers it and tells the remote program the new screen size. Shortcuts use Ctrl+Shift because Ctrl+- is undo in Bash.
- **บันทึก** writes all of the tab's text to a `.txt` file you choose, named after the host, the tab and the time by default. Wrapped lines are joined and colors removed. While a full-screen program such as vi is open, the file holds the text from before it started. A new file is readable by you only (0600 on Linux), because terminal text can hold passwords and other secrets.
- **เชื่อมต่อใหม่** appears when a shell tab ends, for example after `exit` or a dropped network. Click it or press Enter to start a new shell in the same tab, below the old text. Tabs opened from a command in the tools, hosting or services views do not offer it, so commands such as restart or passwd never run again on their own; run them again from their view. When a session ends the desktop leaves any full-screen program's screen and mouse mode; the normal screen's text stays.

## Live dashboard

One SSH transport carries sequential samples. Delays depend on the host and network.

| Metric | Target interval |
|---|---|
| CPU, RAM, swap, aggregate network rates excluding lo | 1 second |
| 1, 5 and 15 minute load averages | 5 seconds |
| Aggregate disk I/O | 1 second |
| Root filesystem space and systemd services | 30 seconds |
| Up to 200 processes sorted by lifetime average CPU from ps | 3 seconds while visible |

**Disk I/O** plots reads in purple and writes in orange for 60 seconds on a shared automatic scale. The busiest device and percentage below indicate time spent handling I/O. The root disk card displays space consumption. The live script samples `/proc/diskstats` within the existing SSH loop and derives rates from consecutive whole-device counters for sd, hd, vd, xvd, NVMe, MMC, DASD and pmem. Missing readings show dashes. A measured idle interval shows zero.

The in-memory CPU and RAM chart covers 60 seconds. Network rates require two samples and include virtual interfaces. **พัก** closes the live connection but retains authentication material in memory. **เริ่ม** reconnects. **รีเฟรช** refreshes the active view. A broken stream stops sampling and retains the last readings. **ตัดการเชื่อมต่อ** closes all sessions and returns to the start page.

## Accounts

Open **บัญชีผู้ใช้** to load local account metadata from /etc/passwd and /etc/group. Search names, UIDs, groups or shells. Select a row for UID/GID, home, shell, groups and sessions reported by who. Refresh to reread the directory.

- UID_MIN and UID_MAX from /etc/login.defs classify regular accounts, defaulting to 1000–60000. The privilege filter highlights UID 0 and membership in sudo, wheel, docker, lxd, disk or admin. Effective permissions depend on server policy.
- With read access to /var/lib/phpcp/panel.db and sqlite3 or Python 3 available, the app reads BluPanel webadmin names, Linux username mappings, service status and site counts. Customers without Linux accounts are included.
- For saved hosts, **ติดป้ายลูกค้าในโปรไฟล์** toggles a local customer label keyed by username and UID. Local labels never grant permissions.

Creating a Linux user does not create a BluPanel Web customer. Locking a Linux password may still allow SSH key login. Directory listing does not read /etc/shadow. Grant only the required permissions. The dashboard requires sh, /proc, /etc/os-release, awk, sleep, hostname, uname and df. The processes view uses procps ps.

## Build and test

Use Go 1.26+, GTK 3 and WebKitGTK 4.1 development packages, pkg-config, a C compiler and Node.js for syntax checks. From the repository root on Linux run the following.

```sh
make test
make linux
make windows
sh tests/openssh.sh
sh tests/customer-source.sh
sh tests/mariadb.sh
node tests/ui.cjs
```

The SSH test needs an unprivileged account, Python 3, ssh-keygen and /usr/sbin/sshd. It uses an isolated signer and temporary keys with a loopback-only server. The test sshd allows TCP forwarding only to a test echo port, to check local, remote and SOCKS tunnels and the refusal of other destinations. When puttygen is installed it also converts the test key to `.ppk` and logs in with that file. It then runs every feature again on a shared connection, as for a server that asks for a one-time code. Sudo mode runs the real sftp-server through a script that behaves like sudo (password, wrong password, NOPASSWD and refusal), so the machine's own sudo is never called. The code prompts themselves are tested against an in-process SSH server in `go test`, because sshd cannot use PAM without root. Keys in `testdata/keys` are test-only fixtures made with PuTTYgen 0.81 and ssh-keygen for `go test`. Customer tests use sqlite3 with a temporary fixture. `tests/mariadb.sh` starts a throwaway MariaDB as the current user on a private socket, leaves the system database server alone, and skips when mariadbd is not installed. UI tests use Chrome and puppeteer-core with a mock bridge. Override CHROME and PUPPETEER_CORE as needed.

Tests exercise PTY startup and resize, a disk usage command, temporary SFTP transfers and file operations, password login against a disposable SSH fixture and UI confirmation without modifying real users or services. The app bundles CodeMirror 5.65.20, jsdiff 8.0.4, xterm.js 6.0.0 and addon-fit 0.11.0 with licenses in `ui/vendor/`.
