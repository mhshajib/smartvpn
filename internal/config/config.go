package config

import (
	"errors"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type AuthConfig struct {
	Username           string `yaml:"username"`
	Password           string `yaml:"password"`
	PrivateKeyPassword string `yaml:"private_key_password"`
	ProfileID          string `yaml:"profile_id"`
}

type VPNConfig struct {
	Name         string   `yaml:"name"`
	OVPNPath     string   `yaml:"ovpn_path"`
	RouteDomains []string `yaml:"route_domains"`

	Enabled    bool     `yaml:"enabled"`
	OpenVPNBin string   `yaml:"openvpn_bin,omitempty"`
	ExtraArgs  []string `yaml:"extra_args,omitempty"`

	Username    string `yaml:"username,omitempty"`
	Password    string `yaml:"password,omitempty"`
	KeyPassword string `yaml:"key_password,omitempty"`

	// Split-DNS: if set we prefer this; else we try to parse pushed DNS from log.
	VPNDNS string `yaml:"vpn_dns,omitempty"`

	// NEW: make split routing automatic (no tray click)
	AutoSplit bool        `yaml:"auto_split"` // apply split routes after connect/reconnect
	AutoDNS   bool        `yaml:"auto_dns"`   // write /etc/resolver/<domain> to VPN DNS
	Auth      *AuthConfig `yaml:"auth,omitempty"`
}

type Config struct {
	VPNs []VPNConfig `yaml:"vpns"`
}

func DefaultConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".smartvpn")
}

func DefaultConfigPath() string {
	return filepath.Join(DefaultConfigDir(), "config.yml")
}

func EnsureConfigDir() (string, error) {
	dir := DefaultConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := DefaultConfigPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		sample := []byte(`vpns:
  - name: example
    enabled: true
    ovpn_path: /path/to/your/file.ovpn
    route_domains: [example.com]
    openvpn_bin: /opt/homebrew/sbin/openvpn
    vpn_dns: "10.8.0.1"
    auto_split: true
    auto_dns: true
    # extra_args: ["--verb","3"]
`)
		_ = os.WriteFile(path, sample, 0o644)
	}
	return dir, nil
}

func LoadConfig(path string) (*Config, error) {
	if path == "" {
		if env := os.Getenv("SMARTVPN_CONFIG"); env != "" {
			path = env
		} else {
			path = DefaultConfigPath()
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.VPNs) == 0 {
		return nil, errors.New("no VPNs defined in config")
	}
	return &cfg, nil
}
