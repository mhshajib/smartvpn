package dns

import (
	"fmt"
	"os"
)

// Writes /etc/resolver/<domain> unless SMARTVPN_ENABLE_DNS=1 is not set (then no-op).
func WriteResolver(domain, nameserver string) error {
	if os.Getenv("SMARTVPN_ENABLE_DNS") != "1" {
		return nil
	}
	_ = os.MkdirAll("/etc/resolver", 0755) // may require sudo; ignore error
	path := fmt.Sprintf("/etc/resolver/%s", domain)
	content := fmt.Sprintf("nameserver %s\n", nameserver)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("write resolver %s failed: %w", domain, err)
	}
	return nil
}

// Removes /etc/resolver/<domain> if present; ignore errors if missing.
func RemoveResolver(domain string) error {
	path := fmt.Sprintf("/etc/resolver/%s", domain)
	_ = os.Remove(path)
	return nil
}
