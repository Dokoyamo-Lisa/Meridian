package sys

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"meridian/internal/proto"
)

// The programs whose use of the host the agent reports (Live.Usage), by their process name (comm).
var usageNames = map[string]string{
	"meridian-agent": "agent", "xray": "xray", "hysteria": "hysteria", "realm": "realm",
	"mita": "mita", "snell-server": "snell-server", "sing-box": "sing-box",
}

const clockTicks = 100 // USER_HZ on Linux

// UsageSampler measures what the agent and the cores take: processor time between two samples and
// resident memory, summed per program. Processes are found by their name, read from /proc - once per
// sample, which the agent takes every 30 seconds, not with every report.
type UsageSampler struct {
	at    time.Time
	ticks map[int]uint64 // pid -> utime+stime at the last sample
	last  []proto.ProcUsage
}

// Sample measures now when every has passed since the last sample, and returns the latest figures.
func (u *UsageSampler) Sample(every time.Duration) []proto.ProcUsage {
	if !u.at.IsZero() && time.Since(u.at) < every {
		return u.last
	}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	now := time.Now()
	secs := now.Sub(u.at).Seconds()
	page := int64(os.Getpagesize())
	ticks := map[int]uint64{}
	sum := map[string]*proto.ProcUsage{}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat := readFile("/proc/" + e.Name() + "/stat")
		open, close := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
		if open < 0 || close < open {
			continue
		}
		name, ok := usageNames[stat[open+1:close]]
		if !ok {
			continue
		}
		f := strings.Fields(stat[close+1:])
		if len(f) < 22 {
			continue
		}
		ut, _ := strconv.ParseUint(f[11], 10, 64)
		st, _ := strconv.ParseUint(f[12], 10, 64)
		rss, _ := strconv.ParseInt(f[21], 10, 64)
		t := ut + st
		ticks[pid] = t
		p := sum[name]
		if p == nil {
			p = &proto.ProcUsage{Name: name}
			sum[name] = p
		}
		p.Procs++
		p.RSS += rss * page
		if prev, ok := u.ticks[pid]; ok && !u.at.IsZero() && secs > 0 && t >= prev {
			p.CPU += float64(t-prev) / clockTicks / secs * 100
		}
	}
	out := make([]proto.ProcUsage, 0, len(sum))
	for _, p := range sum {
		p.CPU = float64(int(p.CPU*10)) / 10
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	u.at, u.ticks, u.last = now, ticks, out
	return out
}
