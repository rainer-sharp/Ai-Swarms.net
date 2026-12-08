// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package remote

import (
	"fmt"
	"net"
	"slices"
	"strconv"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// Resolve bildet remote.listen auf die Adressen ab, auf denen der Hub jetzt
// lauschen kann (§ 3): private:PORT auf jede private Adresse aller
// Schnittstellen, feste Adressen nur, wenn der Rechner sie hat. Fehlende
// Adressen kommen als Warnung zurück; der Knoten startet ohne sie (§ 3.4).
func Resolve(listen []string, ifaceAddrs func() ([]net.Addr, error)) (addrs, warnings []string, err error) {
	own, err := ifaceAddrs()
	if err != nil {
		return nil, nil, err
	}
	var ips []net.IP
	for _, a := range own {
		if n, ok := a.(*net.IPNet); ok {
			ips = append(ips, n.IP)
		}
	}
	add := func(ip net.IP, port int) {
		if a := net.JoinHostPort(ip.String(), strconv.Itoa(port)); !slices.Contains(addrs, a) {
			addrs = append(addrs, a)
		}
	}
	for _, s := range listen {
		ra, err := config.ParseRemoteListen(s)
		if err != nil {
			return nil, nil, err
		}
		if ra.AllPrivate {
			n := len(addrs)
			for _, ip := range ips {
				if config.PrivateIP(ip) {
					add(ip, ra.Port)
				}
			}
			if len(addrs) == n {
				warnings = append(warnings, fmt.Sprintf("%s: keine private adresse auf diesem rechner", s))
			}
			continue
		}
		if slices.ContainsFunc(ips, ra.IP.Equal) {
			add(ra.IP, ra.Port)
		} else {
			warnings = append(warnings, fmt.Sprintf("%s: adresse nicht auf diesem rechner, übersprungen", s))
		}
	}
	return addrs, warnings, nil
}
