#!/bin/sh
# Runs under the current unprivileged user. Does not modify system sshd.
set -eu
[ "$(id -u)" != 0 ] || exit 1
dir=$(mktemp -d "$HOME/.blu-test.XXXXXXXX")
trap 'if [ -n "${pid:-}" ]; then kill "$pid" || true; fi; rm -rf "$dir"' EXIT
export BLU_TEST_KEY="$dir/client"
export BLU_TEST_USER="$(id -un)"
export BLU_TEST_PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
ssh-keygen -q -t ed25519 -N '' -f "$dir/host"
ssh-keygen -q -t ed25519 -N test-only -f "$BLU_TEST_KEY"
export BLU_TEST_FP="$(ssh-keygen -lf "$dir/host.pub" | cut -d ' ' -f2)"
cat > "$dir/config" <<END
ListenAddress 127.0.0.1
Port $BLU_TEST_PORT
HostKey $dir/host
AuthorizedKeysFile $dir/client.pub
AllowUsers $BLU_TEST_USER
AuthenticationMethods publickey
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitTTY yes
SetEnv HISTFILE=/dev/null
Subsystem sftp internal-sftp
DisableForwarding yes
PermitUserRC no
PidFile $dir/pid
END
/usr/sbin/sshd -De -f "$dir/config" &
pid=$!
sleep 1
kill -0 "$pid"
go test -timeout 45s -v -count=1 -run TestLocalSSH .
