//go:build !linux

package sniff

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

const pktOutgoing = 4

type handler func(ts time.Time, pkttype uint8, ethertype uint16, data []byte, wire int)

type capture struct{}

func openCapture(context.Context, int, string, handler, *atomic.Uint64) (*capture, error) {
	return nil, errors.New("the network monitor runs on Linux only")
}

func (c *capture) dead() bool { return true }
func (c *capture) close()     {}
