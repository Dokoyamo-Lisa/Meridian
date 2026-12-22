package service

import "time"

// Unsteady waits a few seconds after services were restarted and says which of them do not stay up: not
// running, or started anew meanwhile (one that crashes is started again and again). Tests replace it.
var Unsteady = func(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	time.Sleep(3 * time.Second)
	first := map[string]int{}
	for _, n := range names {
		first[n], _ = Status(n)
	}
	time.Sleep(5 * time.Second)
	var bad []string
	for _, n := range names {
		if pid, _ := Status(n); pid == 0 || pid != first[n] || !IsActive(n) {
			bad = append(bad, n)
		}
	}
	return bad
}

// Up are those of the services that run now.
var Up = func(names []string) []string {
	var up []string
	for _, n := range names {
		if IsActive(n) {
			up = append(up, n)
		}
	}
	return up
}
