package cores

import (
	"context"
	"fmt"
	"strings"
)

// Move is an upgrade of a core whose processes restart with it, and which goes back when they do not run.
type Move struct {
	Base, Name, Version, Mirror string
	// Up are the services running now, Restart restarts them all (and says how many), and Unsteady says
	// which of some do not stay up.
	Up       []string
	Restart  func() (int, error)
	Unsteady func([]string) []string
	Why      func(service string) string // the last words of one that does not run
}

// Do upgrades: the new version is downloaded and checked while the old one runs, then the processes
// restart. When one that ran before does not stay up with the new version, the old one comes back and they
// restart once more. It returns the version in use before.
func (m Move) Do(ctx context.Context) (string, int, error) {
	prev, err := Upgrade(ctx, m.Base, m.Name, m.Version, m.Mirror)
	if err != nil {
		return prev, 0, err
	}
	if prev == m.Version {
		prev = ""
	}
	n, err := m.Restart()
	bad := m.Unsteady(m.Up)
	if len(bad) == 0 {
		if prev != "" {
			Prune(m.Base, m.Name, m.Version, prev)
		}
		return prev, n, err
	}
	why := strings.TrimSpace(m.Why(bad[0]))
	if prev == "" {
		return prev, n, fmt.Errorf("%s %s does not stay up: %s", m.Name, m.Version, why)
	}
	if err := switchCore(m.Base, m.Name, prev); err != nil {
		return prev, n, fmt.Errorf("%s %s does not stay up (%s), and going back to %s failed: %w", m.Name, m.Version, why, prev, err)
	}
	_, _ = m.Restart()
	return prev, 0, fmt.Errorf("%s %s did not stay up; rolled back to %s: %s", m.Name, m.Version, prev, why)
}
