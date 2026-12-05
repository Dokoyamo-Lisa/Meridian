package panel

import "time"

// perfOn turns on what tests turn off (main_test.go): shared answers and coalesced limit checks.
func perfOn() {
	sharedMax = time.Second
	limitCoalesce = 2 * time.Second
}
