package agent

import (
	"sync"
	"time"

	"meridian/internal/agent/sys"
	"meridian/internal/proto"
)

// Facts about the host that change slowly are looked up at the pace they change, not with every
// report (a live view reports up to twice a second): the listening ports - read from the kernel's
// socket tables, megabytes on a busy server - and what the host supports, every 10 seconds; what the
// agent and the cores take of the host, and the outbox's figures, every 30 seconds (a panel that keeps
// them gets them only when they changed: livesame.go).
const (
	slowFactsEvery = 10 * time.Second
	usageEvery     = 30 * time.Second
)

type slowFacts struct {
	mu      sync.Mutex
	portsAt time.Time
	ports   []int
	capsAt  time.Time
	caps    proto.Caps
	usage   sys.UsageSampler
	box     *proto.OutboxStats
	boxAt   time.Time
}

func (f *slowFacts) listening() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.portsAt.IsZero() || time.Since(f.portsAt) >= slowFactsEvery {
		f.ports, f.portsAt = sys.ListeningPorts(), time.Now()
	}
	return f.ports
}

func (f *slowFacts) hostCaps() proto.Caps {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.capsAt.IsZero() || time.Since(f.capsAt) >= slowFactsEvery {
		f.caps, f.capsAt = sys.Caps(), time.Now()
	}
	return f.caps
}

func (f *slowFacts) use() []proto.ProcUsage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.usage.Sample(usageEvery)
}

// outbox is what keeping the reports on disk cost, measured with the usage: every 30 seconds.
func (f *slowFacts) outbox(o *outbox) *proto.OutboxStats {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.box == nil || time.Since(f.boxAt) >= usageEvery {
		f.box, f.boxAt = o.statsNow(), time.Now()
	}
	return f.box
}
