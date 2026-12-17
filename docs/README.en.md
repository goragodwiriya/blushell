# BluPanel Desktop 0.1.0

A standalone Go and Wails desktop client with a Thai UI. Read Linux snapshots over SSH without installing a server agent, PHP or a web panel. BluHost is independent.

## Use

1. Open `dist/BluPanelDesktop` on x86-64 Linux with GTK 3 and WebKitGTK 4.1, or `dist/BluPanelDesktop.exe` on Windows x64 with WebView2 Runtime. Build the files locally using the steps below.
2. The initial screen is a sample. Select **เพิ่มเซิร์ฟเวอร์** and enter the host, SSH port and an unprivileged username.
3. Select **ตรวจสอบ SSH**. Verify the SHA256 fingerprint against the server console or provider before confirming it. Select a private key and enter its passphrase if encrypted. Press **เชื่อมต่อ**. Account password login and PuTTY PPK files are unsupported.
4. Inspect one-second CPU usage, RAM, root filesystem usage, uptime, OS, kernel and loaded systemd services. Search or filter the list. Select **รีเฟรช** for a new snapshot. Metrics remain available without systemd.
5. Select **ตัดการเชื่อมต่อ** to release the signer and return to the sample. Select a saved server to reconnect or remove it from this device.

## Scope and security

Use a low-privilege account with sh, /proc, /etc/os-release, awk, sleep, hostname, uname and df. The app performs its own host key verification independently of OpenSSH config and known_hosts. A changed key blocks access. Investigate before removing the old entry and verifying a new key.

Optional WebView localStorage profiles contain the host, port, username and fingerprint without additional encryption. The app does not persist private keys or passphrases. Each snapshot sends the embedded probe.sh to sh -s over standard input and closes SSH. A signer stays in memory for refresh until disconnect, successful replacement or exit.

One selected host at a time. No sudo, arbitrary commands, file transfer, persistent remote services or background polling. Preview build. The Windows executable is unsigned. Desktop launch has only been tested on Linux.

## Build and test

Use Go 1.26+, GTK 3 and WebKitGTK 4.1 development files, pkg-config, a C compiler and Node.js for the JavaScript syntax check. On Linux run the following from the repository root.

```sh
make test
make linux
make windows
sh tests/openssh.sh
```

The last command requires an unprivileged user, Python 3, ssh-keygen and a working /usr/sbin/sshd. It starts a temporary server on 127.0.0.1 with throwaway keys and cleans up without changing the system SSH service.
