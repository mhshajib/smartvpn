package routing

import (
	"fmt"
	"os/exec"
)

// AddHostRoute adds a host route for ip via a utun interface.
func AddHostRoute(utun, ip string) error {
	cmd := exec.Command("route", "-n", "add", "-host", ip, "-interface", utun)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("route add %s via %s failed: %v\n%s", ip, utun, err, string(out))
	}
	return nil
}

// DelHostRoute removes a host route for ip via a utun interface (best-effort).
func DelHostRoute(utun, ip string) error {
	cmd := exec.Command("route", "-n", "delete", "-host", ip, "-interface", utun)
	_, _ = cmd.CombinedOutput()
	return nil
}
