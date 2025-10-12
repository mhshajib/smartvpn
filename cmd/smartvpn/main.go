package main

import (
	"log"
	"os"
	"time"

	"smartvpn/internal/app"
	"smartvpn/internal/config"
	"smartvpn/internal/tray"

	"github.com/getlantern/systray"
)

func main() {
	// Ensure ~/.smartvpn exists & seed config if missing
	dir, _ := config.EnsureConfigDir()
	cfgPath := config.DefaultConfigPath()
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		_ = os.WriteFile(cfgPath, []byte(`vpns:
  - name: example
    ovpn_path: /path/to/your/file.ovpn
    route_domains:
      - example.com
`), 0o644)
	}

	log.Printf("=== SmartVPN starting ===")
	log.Printf("Config dir : %s", dir)
	log.Printf("Config file: %s", cfgPath)
	if env := os.Getenv("SMARTVPN_CONFIG"); env != "" {
		log.Printf("SMARTVPN_CONFIG override: %s", env)
	}
	if os.Getenv("SMARTVPN_ENABLE_DNS") != "1" {
		log.Printf("DNS writes disabled (set SMARTVPN_ENABLE_DNS=1 to enable /etc/resolver)")
	}
	if os.Getenv("SMARTVPN_ENABLE_PF") != "1" {
		log.Printf("PF rules disabled (set SMARTVPN_ENABLE_PF=1 to enable pfctl anchor reloads)")
	}

	cfg, err := config.LoadConfig("") // ~/.smartvpn/config.yml or SMARTVPN_CONFIG
	if err != nil {
		log.Fatalf("Failed to load config.yml: %v", err)
	}

	orch := app.NewOrchestrator(cfg)
	tc := tray.NewTrayController(orch)

	// Auto-reload on config changes (then restart)
	_, err = config.WatchConfigFile(func() error {
		log.Printf("Config change detected -> reload + restart")
		if err := orch.ReloadConfig(); err != nil {
			return err
		}
		return orch.RestartAll()
	})
	if err != nil {
		log.Printf("config watcher not started: %v", err)
	}

	// Terminal heartbeat so you see it's alive
	go func() {
		for {
			log.Printf("SmartVPN running. Press Ctrl+C to exit. (config: %s)", cfgPath)
			time.Sleep(5 * time.Second)
		}
	}()

	// Boot system tray (blocks until Quit)
	systray.Run(tc.OnReady, tc.OnExit)
}
