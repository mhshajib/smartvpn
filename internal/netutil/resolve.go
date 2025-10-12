package netutil

import (
	"context"
	"net"
	"time"
)

func ResolveIPv4(host string) ([]string, error) {
	addrs, err := net.LookupIP(host)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(addrs))
	for _, ip := range addrs {
		if ip.To4() != nil {
			out = append(out, ip.String())
		}
	}
	return out, nil
}

// ResolveIPv4WithDNS queries a specific DNS server (udp/53) for A records only.
func ResolveIPv4WithDNS(host, dnsServer string) ([]string, error) {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: 2 * time.Second}
			return d.DialContext(ctx, "udp", net.JoinHostPort(dnsServer, "53"))
		},
	}
	ips, err := resolver.LookupIP(context.Background(), "ip4", host)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		if ip.To4() != nil {
			out = append(out, ip.String())
		}
	}
	return out, nil
}
