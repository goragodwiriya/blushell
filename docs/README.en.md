# BluPanel Desktop 0.4.0

A standalone Thai desktop UI for Linux and Windows. Go and Wails connect to one Linux server over SSH. No remote agent, PHP or web panel installation is required.

[Tools](tools.png) · [Terminal](terminal.png) · [Sample user directory](users.png) · [Sample overview](overview.png)

## Connecting

1. Open `dist/BluPanelDesktop` on x86-64 Linux with GTK 3 and WebKitGTK 4.1, or `dist/BluPanelDesktop.exe` on Windows x64 with WebView2. The Windows binary is unsigned and has not been run on Windows.
2. Select **เพิ่มเซิร์ฟเวอร์**, enter host, SSH port and username and select **ตรวจสอบ SSH**. Compare the SHA256 fingerprint with a trusted provider or console value. Host key verification is independent of OpenSSH config and known_hosts. Investigate any mismatch before removing and recreating the profile.
3. Select an OpenSSH or PEM private key. Click **เชื่อมต่อ**. For encrypted keys first unlock the matching identity locally with ssh-add. The desktop uses SSH_AUTH_SOCK on Linux or OpenSSH Authentication Agent on Windows. Encrypted PEM files without an embedded public key need a matching .pub file. There is no key passphrase field. If the host accepts SSH password authentication, choose **รหัสผ่านบัญชี SSH** to use it instead. Authentication material stays in memory for new connections to this server until switching hosts, disconnecting or closing the app.
4. Select **เปิด Terminal โดยตรง** for a shell without the dashboard. The profile remembers the startup mode and authentication method. Enter the SSH account password each time you sign in with a password. With profile and key location recall enabled, click a saved server to connect. Select **•••** to change files, opt out of key location recall or remove the profile. Removing a profile leaves the key file intact.
5. On first launch the app imports existing WebView profiles. It stores profile metadata and customer tags in BluPanelDesktop/profiles.json and key paths under key-paths in the OS user configuration directory. These are plain text. The app does not copy private key contents or persist passwords. Saving a password profile removes the previously saved key path for that profile. Select a file again if the path was never saved or moved.

## Available SSH tasks

Open **เครื่องมือ** even in the demo to preview commands. When connected in dashboard mode the first visit checks dependencies with `command -v`. Direct terminal mode checks only on **ตรวจคำสั่งใน PATH**. The 29 tasks show command availability in the SSH account’s environment. Actual use depends on program versions, running services and permissions.

| View | Supported tasks |
|---|---|
| Overview → service name | Show status, recent or streaming logs, start, stop, restart, reload, enable or disable a systemd unit at boot |
| Overview → processes | Inspect a PID and send SIGTERM. Recheck the PID before confirming |
| Accounts | Review Linux and hosting accounts, create a Linux user, inspect groups, password age and Cron, change, lock or unlock passwords |
| Tools → system and networking | CPU, RAM, disks, inodes, time, top, IP addresses, routes, traffic counters and UFW status |
| Tools → services and schedules | Check failed services, follow the journal, list sessions, login history and timers, view or edit Cron, list available apt/dnf updates |
| Tools → web, databases and containers | Find runtimes including PHP, Node.js, Python, Go, Java, .NET, Ruby and Rust, check Nginx/Apache and certificates, open MariaDB/psql, list Docker/Podman containers |
| SFTP | Browse directories, preview up to 256 KiB of UTF-8, edit with vi, create folders, rename, chmod, upload, download and remove individual files, links or empty folders |
| Terminal | Run arbitrary commands and interactive programs available to your account, including tasks without a UI shortcut |

Review the host and command before clicking **เรียกคำสั่ง** to open a dedicated tab. Selected actions offer optional sudo. Respond to remote prompts in the terminal. Typed commands run directly and can modify the server. Selecting an upload starts the transfer. Uploads and downloads create new files only. SFTP must be enabled remotely. Each SFTP operation has a two-minute deadline and can delay dashboard sampling.

## Using the SSH terminal

Select **Terminal** from the dashboard or open directly to bypass Linux reporting. The remote server must allow a PTY. Use **+ Shell** to add tabs and **ขยาย** for a larger view. Try `top` and press `q` to quit. Ctrl+Shift+C and Ctrl+Shift+V copy and paste. Multiline pastes require confirmation.

Each tab and SFTP use SSH connections independent of the dashboard. Shells remain open while changing views or pausing monitoring. The app manages one server at a time. Switching hosts, disconnecting or closing the app closes all tabs and may lose unsaved work. Direct PPK support, keyboard-interactive/MFA, port forwarding, Serial and Telnet are unavailable.

## Live dashboard

One SSH transport carries sequential samples. Delays depend on the host and network.

| Metric | Target interval |
|---|---|
| CPU, RAM, swap, aggregate network rates excluding lo | 1 second |
| 1, 5 and 15 minute load averages | 5 seconds |
| Root filesystem and systemd services | 30 seconds |
| Up to 200 processes sorted by lifetime average CPU from ps | 3 seconds while visible |

The in-memory CPU and RAM chart covers 60 seconds. Network rates require two samples and include virtual interfaces. **พัก** closes the live connection but retains authentication material in memory. **เริ่ม** reconnects. **รีเฟรช** refreshes the active view. A broken stream stops sampling and retains the last readings. **ตัดการเชื่อมต่อ** closes all sessions and returns to the demo.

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
node tests/ui.cjs
```

The SSH test needs an unprivileged account, Python 3, ssh-keygen and /usr/sbin/sshd. It uses an isolated signer and temporary keys with a loopback-only server. Customer tests use sqlite3 with a temporary fixture. UI tests use Chrome and puppeteer-core with a mock bridge. Override CHROME and PUPPETEER_CORE as needed.

Tests exercise PTY startup and resize, a disk usage command, temporary SFTP transfers and file operations, password login against a disposable SSH fixture and UI confirmation without modifying real users or services. The app bundles xterm.js 6.0.0 and addon-fit 0.11.0 with licenses in `ui/vendor/`.
