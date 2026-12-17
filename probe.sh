set -eu
export LC_ALL=C
test "$(uname -s)" = Linux || exit 20
echo BLU1
hostname
awk -F= '/^PRETTY_NAME=/{sub(/^PRETTY_NAME=/,"");gsub(/^"|"$/,"");print; found=1;exit} END{if(!found)print "Linux"}' /etc/os-release
uname -r
awk '{printf "%.0f\n",$1}' /proc/uptime
awk '/^processor[[:space:]]*:/{n++} END {print n+0}' /proc/cpuinfo
awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} END{print t,a}' /proc/meminfo
cpu() { awk '/^cpu /{for(i=2;i<=9;i++)t+=$i; printf "%.0f %.0f\n",t,$5+$6; exit}' /proc/stat; }
cpu
sleep 1
cpu
df -Pk / | awk 'NR==2 {print $2,$3}'
if command -v systemctl >/dev/null && list=$(systemctl list-units --type=service --all --no-legend --plain --no-pager 2>/dev/null); then
 echo SYSTEMD
 printf '%s\n' "$list" | awk '$1 ~ /\.service$/ {print $1,$3,$4}'
else
 echo UNAVAILABLE
fi
echo END
