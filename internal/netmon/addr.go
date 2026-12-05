package netmon

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
)

// Scope is what kind of address the other side of a connection has.
type Scope string

const (
	ScopePublic    Scope = "public"    // the Internet
	ScopeLocal     Scope = "local"     // a private, link-local or shared network (the host's neighbours)
	ScopeLoopback  Scope = "loopback"  // the host itself
	ScopeMulticast Scope = "multicast" // multicast or broadcast
)

var sharedNAT = netip.MustParsePrefix("100.64.0.0/10") // carrier-grade NAT (RFC 6598)

// ScopeOf says what kind of address a is.
func ScopeOf(a netip.Addr) Scope {
	a = a.Unmap()
	switch {
	case a.IsLoopback() || a.IsUnspecified():
		return ScopeLoopback
	case a.IsMulticast() || a.IsLinkLocalMulticast() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}):
		return ScopeMulticast
	case a.IsPrivate() || a.IsLinkLocalUnicast() || sharedNAT.Contains(a):
		return ScopeLocal
	}
	return ScopePublic
}

// Set is a set of address ranges, for blocklists and favourites.
type Set struct {
	prefixes []netip.Prefix // sorted, merged where one holds another
}

// Len is how many ranges the set holds.
func (s *Set) Len() int { return len(s.prefixes) }

// Prefixes returns the ranges.
func (s *Set) Prefixes() []netip.Prefix { return slices.Clone(s.prefixes) }

// Contains says whether a falls in one of the set's ranges.
func (s *Set) Contains(a netip.Addr) bool {
	if s == nil || len(s.prefixes) == 0 {
		return false
	}
	a = a.Unmap()
	// the ranges are sorted by first address
	i, found := slices.BinarySearchFunc(s.prefixes, a, func(p netip.Prefix, a netip.Addr) int { return p.Addr().Compare(a) })
	if found {
		return true
	}
	// merged ranges never overlap: only the last one starting before a can hold it
	return i > 0 && s.prefixes[i-1].Contains(a)
}

// NewSet builds a set from ranges.
func NewSet(prefixes []netip.Prefix) *Set {
	ps := make([]netip.Prefix, 0, len(prefixes))
	for _, p := range prefixes {
		if p.IsValid() {
			ps = append(ps, p.Masked())
		}
	}
	slices.SortFunc(ps, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})
	out := ps[:0]
	for _, p := range ps {
		if n := len(out); n > 0 && out[n-1].Contains(p.Addr()) && out[n-1].Bits() <= p.Bits() {
			continue // held by the range before
		}
		out = append(out, p)
	}
	return &Set{prefixes: slices.Clip(out)}
}

// MaxListLines is the most lines ParseList reads.
const MaxListLines = 500_000

// ParseList reads a blocklist: one address, range in CIDR form (10.0.0.0/8) or first-last range per
// line; '#' and ';' start comments, and a line may carry more after the address (separated by
// spaces, commas or tabs, as published lists do). bad counts lines that held no address.
func ParseList(r io.Reader) (prefixes []netip.Prefix, bad int, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024)
	n := 0
	for sc.Scan() {
		n++
		if n > MaxListLines {
			return nil, 0, fmt.Errorf("the list has more than %d lines - split it", MaxListLines)
		}
		line := sc.Text()
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
		if len(f) == 0 {
			continue
		}
		ps, ok := parseEntry(f[0])
		if !ok {
			bad++
			continue
		}
		prefixes = append(prefixes, ps...)
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, 0, errors.New("a line of the list is longer than 64 KB - is it a text file?")
		}
		return nil, 0, err
	}
	return prefixes, bad, nil
}

// ParseEntry reads one address, CIDR range or first-last range.
func ParseEntry(s string) ([]netip.Prefix, bool) { return parseEntry(strings.TrimSpace(s)) }

func parseEntry(s string) ([]netip.Prefix, bool) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return []netip.Prefix{p.Masked()}, true
	}
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		return []netip.Prefix{netip.PrefixFrom(a, a.BitLen())}, true
	}
	if x, y, ok := strings.Cut(s, "-"); ok {
		a, e1 := netip.ParseAddr(strings.TrimSpace(x))
		b, e2 := netip.ParseAddr(strings.TrimSpace(y))
		if e1 != nil || e2 != nil || a.Is4() != b.Is4() || b.Less(a) {
			return nil, false
		}
		return rangePrefixes(a.Unmap(), b.Unmap()), true
	}
	return nil, false
}

// rangePrefixes covers first..last with the fewest CIDR ranges.
func rangePrefixes(first, last netip.Addr) []netip.Prefix {
	var out []netip.Prefix
	for len(out) < 256 {
		bits := first.BitLen()
		// the largest block that starts at first and ends at or before last
		for bits > 0 {
			p := netip.PrefixFrom(first, bits-1).Masked()
			if p.Addr() != first || lastOf(p).Compare(last) > 0 {
				break
			}
			bits--
		}
		p := netip.PrefixFrom(first, bits)
		out = append(out, p)
		end := lastOf(p)
		if end.Compare(last) >= 0 {
			break
		}
		first = end.Next()
		if !first.IsValid() {
			break
		}
	}
	return out
}

func lastOf(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}
