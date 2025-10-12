package pf

import (
	"os"
	"os/exec"
)

// ApplyRules writes the anchor and reloads PF iff SMARTVPN_ENABLE_PF=1.
// Otherwise it's a no-op (safe default).
func ApplyRules(rules string) error {
	if os.Getenv("SMARTVPN_ENABLE_PF") != "1" {
		return nil
	}

	const anchor = "/etc/pf.anchors/smartvpn"
	if err := os.WriteFile(anchor, []byte(rules), 0644); err != nil {
		return err
	}

	// Validate pf.conf before reload
	test := exec.Command("pfctl", "-nf", "/etc/pf.conf")
	test.Stdout, test.Stderr = os.Stdout, os.Stderr
	if err := test.Run(); err != nil {
		return err
	}

	// Enable PF (ignore error if already enabled)
	_ = exec.Command("pfctl", "-E").Run()

	// Reload rules
	reload := exec.Command("pfctl", "-f", "/etc/pf.conf")
	reload.Stdout, reload.Stderr = os.Stdout, os.Stderr
	return reload.Run()
}
