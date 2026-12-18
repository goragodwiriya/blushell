package main

import (
	"bufio"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

//go:embed live.sh
var liveScript string

type diskReading struct{ read, written, ticks int64 }
type DiskActivity struct {
	Read, Write, Busy float64
	Device            string
}

type counters struct {
	disks               map[string]diskReading
	total, idle, rx, tx int64
	seconds             float64
}
type Process struct {
	PID         int
	CPU, Memory float64
	Name        string
}
type Sample struct {
	DiskIO                                                     *DiskActivity
	CPU, Receive, Transmit                                     *float64
	Memory, MemoryUsed, Swap, SwapUsed, Uptime, Disk, DiskUsed int64
	Load                                                       []string
	Services                                                   []Service
	Systemd                                                    bool
	Processes                                                  []Process
}
type monitor struct {
	conn                      *transport
	input                     io.WriteCloser
	output                    *bufio.Scanner
	last                      counters
	loadAt, diskAt, processAt time.Time
}

func (d *Desktop) stop() {
	if d.live != nil {
		d.live.conn.Close()
		d.live = nil
	}
}
func (d *Desktop) Pause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
}
func (m *monitor) flags(now time.Time, processes, force bool) string {
	flags := "M"
	if force || !now.Before(m.loadAt) {
		flags += "L"
		m.loadAt = now.Add(5 * time.Second)
	}
	if force || !now.Before(m.diskAt) {
		flags += "D"
		m.diskAt = now.Add(30 * time.Second)
	}
	if !processes {
		m.processAt = time.Time{}
	} else if force || !now.Before(m.processAt) {
		flags += "P"
		m.processAt = now.Add(3 * time.Second)
	}
	return flags
}
func (m *monitor) start() error {
	s, err := m.conn.NewSession()
	if err != nil {
		return err
	}
	if m.input, err = s.StdinPipe(); err != nil {
		return err
	}
	out, err := s.StdoutPipe()
	if err != nil {
		return err
	}
	m.output = bufio.NewScanner(out)
	// Quote only the embedded constant. No user data is part of the command.
	return s.Start("sh -c '" + strings.ReplaceAll(liveScript, "'", "'\\''") + "'")
}
func (d *Desktop) Tick(processes, force bool) (Sample, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.auth == nil {
		return Sample{}, errors.New("กรุณาเชื่อมต่อก่อน")
	}
	if d.live == nil {
		c, _, err := handshake(d.profile, d.auth)
		if err != nil {
			return Sample{}, err
		}
		d.live = &monitor{conn: c}
	}
	v, err := d.live.poll(processes, force)
	if err != nil {
		d.stop()
		return Sample{}, errors.New("อ่านข้อมูลสดไม่ได้ การเชื่อมต่ออาจขาดหาย กดเริ่มเพื่อเชื่อมต่อใหม่")
	}
	return v, nil
}
func (m *monitor) poll(processes, force bool) (Sample, error) {
	var z Sample
	m.conn.netConn.SetDeadline(time.Now().Add(8 * time.Second))
	if m.output == nil {
		if err := m.start(); err != nil {
			return z, err
		}
	}
	flags := m.flags(time.Now(), processes, force)
	if _, err := io.WriteString(m.input, flags+"\n"); err != nil {
		return z, err
	}
	v, err := m.parseFrame(flags)
	if err == nil {
		m.conn.netConn.SetDeadline(time.Time{})
	}
	return v, err
}

func (m *monitor) parseFrame(flags string) (Sample, error) {
	var v Sample
	var prev = m.last
	var now counters
	var available, free int64
	if strings.Contains(flags, "P") {
		v.Processes = []Process{}
	}
	size := 0
	for m.output.Scan() {
		line := m.output.Text()
		size += len(line) + 1
		if size > 512*1024 {
			return v, invalid
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "M":
			_, err := fmt.Sscan(line[1:], &now.total, &now.idle, &v.Memory, &available, &v.Swap, &free, &now.rx, &now.tx, &now.seconds)
			if err != nil || v.Memory <= 0 || available < 0 || available > v.Memory || free < 0 || free > v.Swap || now.rx < 0 || now.tx < 0 || now.seconds <= 0 || math.IsNaN(now.seconds) || math.IsInf(now.seconds, 0) {
				return v, invalid
			}
			v.MemoryUsed = v.Memory - available
			v.SwapUsed = v.Swap - free
			v.Uptime = int64(now.seconds)
			if elapsed := now.seconds - prev.seconds; prev.seconds > 0 && elapsed > 0 {
				total, idle := now.total-prev.total, now.idle-prev.idle
				if total > 0 && idle >= 0 && idle <= total {
					cpu := math.Round(1000*(1-float64(idle)/float64(total))) / 10
					v.CPU = &cpu
				}
				if now.rx >= prev.rx && now.tx >= prev.tx {
					rx, tx := float64(now.rx-prev.rx)/elapsed, float64(now.tx-prev.tx)/elapsed
					v.Receive = &rx
					v.Transmit = &tx
				}
			}
		case "I":
			if len(fields) != 5 {
				continue
			}
			var disk diskReading
			if _, err := fmt.Sscan(strings.Join(fields[2:], " "), &disk.read, &disk.written, &disk.ticks); err != nil || disk.read < 0 || disk.written < 0 || disk.ticks < 0 {
				continue
			}
			if now.disks == nil {
				now.disks = make(map[string]diskReading)
			}
			now.disks[fields[1]] = disk
		case "L":
			if len(fields) != 4 {
				return v, invalid
			}
			v.Load = fields[1:]
		case "D":
			if _, err := fmt.Sscan(line[1:], &v.Disk, &v.DiskUsed); err != nil || v.Disk <= 0 || v.DiskUsed < 0 || v.DiskUsed > v.Disk {
				return v, invalid
			}
		case "SYSTEMD", "UNAVAILABLE":
			v.Systemd = fields[0] == "SYSTEMD"
			v.Services = []Service{}
		case "S":
			if len(fields) != 4 || !v.Systemd {
				return v, invalid
			}
			v.Services = append(v.Services, Service{fields[1], fields[2], fields[3]})
		case "P":
			var p Process
			if len(fields) < 5 || v.Processes == nil || len(v.Processes) >= 200 {
				return v, invalid
			}
			if _, err := fmt.Sscan(line[1:], &p.PID, &p.CPU, &p.Memory); err != nil || math.IsNaN(p.CPU) || math.IsInf(p.CPU, 0) || math.IsNaN(p.Memory) || math.IsInf(p.Memory, 0) {
				return v, invalid
			}
			p.Name = strings.Join(fields[4:], " ")
			v.Processes = append(v.Processes, p)
		case "END":
			if now.total <= 0 || (strings.Contains(flags, "D") && (v.Disk == 0 || v.Services == nil)) || (strings.Contains(flags, "L") && v.Load == nil) {
				return v, invalid
			}
			v.DiskIO = diskActivity(prev, now)
			m.last = now
			return v, nil
		}
	}
	return v, invalid
}

// Diskstats counts 512-byte sectors and milliseconds in flight. Throughput
// adds across devices. Busy time is the maximum, not the sum or the mean.
func diskActivity(prev, now counters) *DiskActivity {
	elapsed := now.seconds - prev.seconds
	if elapsed <= 0 || prev.seconds <= 0 {
		return nil
	}
	var out *DiskActivity
	for name, cur := range now.disks {
		old, ok := prev.disks[name]
		if !ok || cur.read < old.read || cur.written < old.written || cur.ticks < old.ticks {
			continue
		}
		if out == nil {
			out = &DiskActivity{}
		}
		out.Read += float64(cur.read-old.read) * 512 / elapsed
		out.Write += float64(cur.written-old.written) * 512 / elapsed
		busy := float64(cur.ticks-old.ticks) / (elapsed * 10)
		if busy > out.Busy || (busy > 0 && busy == out.Busy && name < out.Device) {
			out.Busy = busy
			out.Device = name
		}
	}
	if out != nil {
		out.Busy = math.Round(math.Min(100, out.Busy)*10) / 10
	}
	return out
}
