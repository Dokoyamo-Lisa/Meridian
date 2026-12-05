//go:build linux

package nft

import "github.com/ti-mo/conntrack"

// flushForwards forgets the connections the kernel forwards: those whose forward is no longer in the
// table (its mark is not kept) and those whose forward now leads elsewhere (drop). Without their
// conntrack entries, packets of a connection that was open meet the new rules - or none - and stop.
func flushForwards(keep, drop map[uint32]bool) int {
	c, err := conntrack.Dial(nil)
	if err != nil {
		return 0
	}
	defer c.Close()
	flows, err := c.DumpFilter(conntrack.NewFilter().Mark(markBase).MarkMask(0xffff0000), nil)
	if err != nil {
		return 0
	}
	n := 0
	for _, f := range flows {
		if keep[f.Mark] && !drop[f.Mark] {
			continue
		}
		if c.Delete(f) == nil {
			n++
		}
	}
	return n
}
