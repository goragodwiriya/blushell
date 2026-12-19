#!/bin/sh
# Runs under the current unprivileged user. Does not modify system sshd.
set -eu
[ "$(id -u)" != 0 ] || exit 1
dir=$(mktemp -d "$HOME/.blu-test.XXXXXXXX")
trap 'if [ -n "${pid:-}" ]; then kill "$pid" || true; fi; rm -rf "$dir"' EXIT
export BLU_TEST_KEY="$dir/client"
export BLU_TEST_USER="$(id -un)"
export BLU_TEST_PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
export BLU_TEST_ECHO="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
ssh-keygen -q -t ed25519 -N '' -f "$dir/host"
ssh-keygen -q -t ed25519 -N test-only -f "$BLU_TEST_KEY"
export BLU_TEST_FP="$(ssh-keygen -lf "$dir/host.pub" | cut -d ' ' -f2)"
export BLU_TEST_HOST_PUB="$dir/host.pub"
# The same client key as a PuTTY v3 file, when PuTTYgen is installed.
if command -v puttygen >/dev/null; then
  printf test-only > "$dir/pass"
  puttygen -q "$BLU_TEST_KEY" --old-passphrase "$dir/pass" -P --new-passphrase "$dir/pass" \
    --ppk-param memory=1024,passes=2 -O private -o "$dir/client.ppk"
  export BLU_TEST_PPK="$dir/client.ppk"
fi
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
# TCP forwarding only, to the test's echo port and to itself as a jump host;
# no agent, X11 or socket forwarding.
AllowTcpForwarding yes
PermitOpen 127.0.0.1:$BLU_TEST_ECHO 127.0.0.1:$BLU_TEST_PORT
AllowAgentForwarding no
AllowStreamLocalForwarding no
X11Forwarding no
PermitUserRC no
PidFile $dir/pid
END
/usr/sbin/sshd -De -f "$dir/config" &
pid=$!
sleep 1
kill -0 "$pid"
go test -timeout 45s -v -count=1 -run TestLocalSSH .
