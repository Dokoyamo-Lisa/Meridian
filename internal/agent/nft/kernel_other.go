//go:build !linux

package nft

import "errors"

var errNoKernel = errors.New("nf_tables is part of Linux")

func kernelRules(string) (map[string][2]uint64, error) { return nil, errNoKernel }
func kernelRates() (map[string][2]uint64, error)       { return nil, errNoKernel }
func kernelTable(string) (bool, error)                 { return false, errNoKernel }
