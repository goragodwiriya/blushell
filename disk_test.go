package main

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDiskActivity(t *testing.T) {
	m := monitor{output: bufio.NewScanner(strings.NewReader(`M 100 20 500 10 0 0 1 2 1
I sda 10 20 30
I nvme0n1 500 500 500
END
M 200 30 500 10 0 0 2 3 3
I sda 12 24 530
I nvme0n1 506 500 2000
I sdb 10000 10000 10000
END
M 300 50 500 10 0 0 3 4 4
I sda 1 1 1
I nvme0n1 506 500 2000
END
M 400 70 500 10 0 0 4 5 5
END
`))}
	for i, want := range []*DiskActivity{nil, {2048, 1024, 75, "nvme0n1"}, {}, nil} {
		v, err := m.parseFrame("M")
		if err != nil || (want == nil) != (v.DiskIO == nil) || (want != nil && *want != *v.DiskIO) {
			t.Fatalf("frame %d: %+v %v", i, v.DiskIO, err)
		}
	}
}
func TestDiskSampling(t *testing.T) {
	file := t.TempDir() + "/stats"
	var fixture strings.Builder
	for _, name := range []string{"sda1", "sda", "nvme0n1p1", "nvme0n1", "xvda", "xvda2", "vda", "vda1", "mmcblk0p1", "mmcblk0", "zram0", "md0", "dm-1", "loop5"} {
		fixture.WriteString("8 0 " + name + " 1 2 3 4 5 6 7 8 9 10 11\n")
	}
	if err := os.WriteFile(file, []byte(fixture.String()), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, file + ".missing"} {
		cmd := exec.Command("sh", "-c", strings.ReplaceAll(liveScript, "/proc/diskstats", path))
		cmd.Stdin = strings.NewReader("M\n")
		b, err := cmd.Output()
		if err != nil || !strings.HasSuffix(string(b), "END\n") {
			t.Fatal(err, string(b))
		}
		want := 5
		if path != file {
			want = 0
		}
		if strings.Count(string(b), "\nI ") != want || strings.Count(string(b), " 3 7 10\n") != want {
			t.Fatal(string(b))
		}
	}
}
