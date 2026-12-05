//go:build !linux

package nft

// flushForwards needs Linux's conntrack; elsewhere (a development Mac) there is nothing to forget.
func flushForwards(keep, drop map[uint32]bool) int { return 0 }
