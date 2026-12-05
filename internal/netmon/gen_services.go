//go:build ignore

// gen_services turns IANA's service registry CSV into services.txt: "proto port name[ !]" per line.
//
//	curl -fsSLo /tmp/iana.csv https://www.iana.org/assignments/service-names-port-numbers/service-names-port-numbers.csv
//	go run gen_services.go /tmp/iana.csv > services.txt
package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9.+_-]{0,31}$`)

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		panic(err)
	}
	type row struct {
		proto string
		port  int
		name  string
		bad   bool
	}
	seen := map[string]bool{}
	var rows []row
	for _, rec := range recs[1:] {
		if len(rec) < 3 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(rec[0]))
		proto := strings.ToLower(strings.TrimSpace(rec[2]))
		if name == "" || !nameRE.MatchString(name) || (proto != "tcp" && proto != "udp") {
			continue
		}
		ports := strings.TrimSpace(rec[1])
		lo, hi := ports, ports
		if a, b, ok := strings.Cut(ports, "-"); ok {
			lo, hi = a, b
		}
		l, e1 := strconv.Atoi(lo)
		h, e2 := strconv.Atoi(hi)
		if e1 != nil || e2 != nil || l < 1 || h > 65535 || h-l > 64 {
			continue
		}
		bad := len(rec) > 10 && strings.TrimSpace(rec[10]) != ""
		for p := l; p <= h; p++ {
			k := fmt.Sprintf("%s/%d", proto, p)
			if seen[k] {
				continue
			}
			seen[k] = true
			rows = append(rows, row{proto, p, name, bad})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].proto != rows[j].proto {
			return rows[i].proto < rows[j].proto
		}
		return rows[i].port < rows[j].port
	})
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(w, "# Generated from the IANA Service Name and Transport Protocol Port Number Registry")
	fmt.Fprintln(w, "# (https://www.iana.org/assignments/service-names-port-numbers). Do not edit by hand.")
	fmt.Fprintln(w, "# proto port name - a trailing ! marks a port IANA lists unauthorized use of.")
	for _, x := range rows {
		mark := ""
		if x.bad {
			mark = " !"
		}
		fmt.Fprintf(w, "%s %d %s%s\n", x.proto, x.port, x.name, mark)
	}
	w.Flush()
}
