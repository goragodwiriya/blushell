# BluPanel Desktop 0.3.0

A standalone Thai desktop UI for Linux and Windows. Go and Wails connect to one Linux server over SSH. No remote agent, PHP or web panel installation is required.

[Sample user directory](users.png) · [Sample overview](overview.png)

## Connecting

1. Open `dist/BluPanelDesktop` on x86-64 Linux with GTK 3 and WebKitGTK 4.1, or `dist/BluPanelDesktop.exe` on Windows x64 with WebView2. The Windows binary is unsigned and has not been run on Windows.
2. Select **เพิ่มเซิร์ฟเวอร์**, enter host, SSH port and username and select **ตรวจสอบ SSH**. Compare the SHA256 fingerprint with a trusted provider or console value. Host key verification is independent of OpenSSH config and known_hosts. Investigate any mismatch before removing and recreating the profile.
3. Select an OpenSSH or PEM private key. Click **เชื่อมต่อ**. For encrypted keys first unlock the matching identity locally with ssh-add. The desktop uses SSH_AUTH_SOCK on Linux or OpenSSH Authentication Agent on Windows. Encrypted PEM files without an embedded public key need a matching .pub file. No passphrase field, SSH password login or direct PPK support.
4. With profile and key location recall enabled, click a saved server to connect. Select **•••** to change files, opt out of key location recall or remove the profile. Removing a profile leaves the key file intact.
5. On first launch the app imports existing WebView profiles. It stores profile metadata and customer tags in BluPanelDesktop/profiles.json and key paths under key-paths in the OS user configuration directory. These are plain text. The app does not copy private key contents or persist passphrases. Select a file again if the path was never saved or moved.

## Live dashboard

One SSH transport carries sequential samples. Delays depend on the host and network.

| Metric | Target interval |
|---|---|
| CPU, RAM, swap, aggregate network rates excluding lo | 1 second |
| 1, 5 and 15 minute load averages | 5 seconds |
| Root filesystem and systemd services | 30 seconds |
| Up to 200 processes sorted by lifetime average CPU from ps | 3 seconds while visible |

The in-memory CPU and RAM chart covers 60 seconds. Network rates require two samples and include virtual interfaces. **พัก** closes the live connection but retains the signer in memory. **เริ่ม** reconnects. **รีเฟรช** refreshes the active view. A broken stream stops sampling and retains the last readings. **ตัดการเชื่อมต่อ** releases the signer and returns to the demo.

## Accounts

Open **บัญชีผู้ใช้** to load local account metadata from /etc/passwd and /etc/group. Search names, UIDs, groups or shells. Select a row for UID/GID, home, shell, groups and sessions reported by who. Refresh to reread the directory.

- UID_MIN and UID_MAX from /etc/login.defs classify regular accounts, defaulting to 1000–60000. The privilege filter highlights UID 0 and membership in sudo, wheel, docker, lxd, disk or admin. Effective permissions depend on server policy.
- With read access to /var/lib/phpcp/panel.db and sqlite3 or Python 3 available, the app reads BluPanel webadmin names, Linux username mappings, service status and site counts. Customers without Linux accounts are included.
- For saved hosts, **ติดป้ายลูกค้าในโปรไฟล์** toggles a local customer label keyed by username and UID. Local labels never grant permissions.

Server access is read-only. No user creation, suspension, deletion, privilege changes or /etc/shadow access. Use an unprivileged account with sh, /proc, /etc/os-release, awk, sleep, hostname, uname and df. The processes view uses procps ps.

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
