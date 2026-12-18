# One persistent, read-only command. Input contains only sampling flags.
set -eu
export LC_ALL=C
while IFS= read -r flags; do
  awk '
    /^cpu / {for(i=2;i<=9;i++)t+=$i; idle=$5+$6;nextfile}
    /^MemTotal:/ {mt=$2}
    /^MemAvailable:/ {ma=$2}
    /^SwapTotal:/ {st=$2}
    /^SwapFree:/ {sf=$2}
    FILENAME=="/proc/uptime" {uptime=$1}
    FILENAME=="/proc/net/dev" && $1 ~ /:$/ && $1!="lo:" {rx+=$2;tx+=$10}
    END {printf "M %.0f %.0f %.0f %.0f %.0f %.0f %.0f %.0f %.2f\n", t,idle,mt,ma,st,sf,rx,tx,uptime
      # Whole devices only. getline lets CPU and RAM continue on restricted hosts.
      while ((getline < "/proc/diskstats") > 0) {
        if (NF>=14 && $3 ~ /^((sd|hd|vd|xvd)[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+|dasd[a-z]+|pmem[0-9]+)$/)
          print "I",$3,$6,$10,$13
      }
    }
  ' /proc/stat /proc/meminfo /proc/uptime /proc/net/dev
  case "$flags" in *L*) awk '{print "L",$1,$2,$3}' /proc/loadavg;; esac
  case "$flags" in *D*)
    df -Pk / | awk 'NR==2 {print "D",$2,$3}'
    if list=$(systemctl list-units --type=service --all --no-legend --plain --no-pager 2>/dev/null); then
      echo SYSTEMD
      printf '%s\n' "$list" | awk '$1 ~ /\.service$/ {print "S",$1,$3,$4}'
    else
      echo UNAVAILABLE
    fi
  ;; esac
  case "$flags" in *P*)
    if command -v ps >/dev/null; then
      ps -eo pid=,pcpu=,pmem=,comm= --sort=-pcpu 2>/dev/null | awk 'NR<=200 {print "P",$0}'
    fi
  ;; esac
  echo END
done
