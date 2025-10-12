package netutil

import (
	"context"
	"net"
	"time"
)

// ResolveWithDNS resolves A records for a domain using a specific DNS server (ip: "1.2.3.4").
// Returns unique IPv4 strings.
func ResolveWithDNS(domain, dnsIP string) ([]string, error) {
	d := &net.Dialer{Timeout: 3 * time.Second}
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return d.DialContext(ctx, "udp", net.JoinHostPort(dnsIP, "53"))
		},
	}
	ips, err := r.LookupIP(context.Background(), "ip4", domain)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, ip := range ips {
		s := ip.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
}
