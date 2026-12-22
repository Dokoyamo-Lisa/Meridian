//go:build !linux

package listen

import "errors"

func diagSockets() ([]rawSocket, error) { return nil, errors.New("linux only") }
