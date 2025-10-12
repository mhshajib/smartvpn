package tray

import (
	_ "embed"
	"fmt"
	"log"
	"os/exec"
	"time"

	"smartvpn/internal/app"
	"smartvpn/internal/config"

	"github.com/getlantern/systray"
)

//
// Embed the icons (place them at internal/tray/icons/)
//

//go:embed icons/vpn_on.png
var iconOn []byte

//go:embed icons/vpn_off.png
var iconOff []byte

type TrayController struct {
	o *app.Orchestrator

	// Title (read-only)
	title *systray.MenuItem

	// Actions
	startAll   *systray.MenuItem
	stopAll    *systray.MenuItem
	restartAll *systray.MenuItem

	// Utilities
	openCfg *systray.MenuItem
	openDir *systray.MenuItem
	quit    *systray.MenuItem

	// Status rows per VPN (read-only)
	vpnStatusItem map[string]*systray.MenuItem

	// Busy state for transitional labels + disabling buttons
	busy      bool
	busyLabel string
}

func NewTrayController(o *app.Orchestrator) *TrayController {
	return &TrayController{o: o, vpnStatusItem: map[string]*systray.MenuItem{}}
}

func (t *TrayController) OnReady() {
	// Initial icon & metadata
	systray.SetIcon(iconOff)
	// systray.SetTitle("SmartVPN")
	systray.SetTooltip("SmartVPN")

	// Title line (disabled)
	t.title = systray.AddMenuItem("SmartVPN (DOWN)", "")
	t.title.Disable()
	systray.AddSeparator()

	// Primary actions (visibility toggled by current state)
	t.startAll = systray.AddMenuItem("Start", "")
	t.stopAll = systray.AddMenuItem("Stop", "")
	t.restartAll = systray.AddMenuItem("Restart", "")
	systray.AddSeparator()

	// Utilities
	t.openCfg = systray.AddMenuItem("Open config.yml", "")
	t.openDir = systray.AddMenuItem("Open ~/.smartvpn", "")
	t.quit = systray.AddMenuItem("Quit", "")

	systray.AddSeparator()

	// Status section
	if cfg, err := config.LoadConfig(""); err == nil {
		header := systray.AddMenuItem("Status", "")
		header.Disable()
		for _, v := range cfg.VPNs {
			lbl := fmt.Sprintf("%s — Stopped", v.Name)
			item := systray.AddMenuItem(lbl, "")
			item.Disable()
			t.vpnStatusItem[v.Name] = item
		}
	}

	// Click handlers
	go t.loopClicks()

	// Live refresh of menu & icon
	go func() {
		for {
			t.refreshMenuAndIcon()
			time.Sleep(1 * time.Second)
		}
	}()
}

func (t *TrayController) OnExit() {}

// ---------------- internals ----------------

func (t *TrayController) loopClicks() {
	for {
		select {
		case <-t.startAll.ClickedCh:
			if t.busy {
				continue
			}
			t.markBusy("STARTING…")
			go func() {
				if err := t.o.StartAll(); err != nil {
					log.Printf("StartAll error: %v", err)
					t.title.SetTitle("SmartVPN (START FAILED)")
				}
				t.clearBusy()
			}()

		case <-t.stopAll.ClickedCh:
			if t.busy {
				continue
			}
			t.markBusy("STOPPING…")
			go func() {
				if err := t.o.StopAll(); err != nil {
					log.Printf("StopAll error: %v", err)
					t.title.SetTitle("SmartVPN (STOP FAILED)")
				}
				// Optional: full cleanup
				// _ = t.o.ClearSplitRouting()
				t.clearBusy()
			}()

		case <-t.restartAll.ClickedCh:
			if t.busy {
				continue
			}
			t.markBusy("RESTARTING…")
			go func() {
				if err := t.o.RestartAll(); err != nil {
					log.Printf("RestartAll error: %v", err)
					t.title.SetTitle("SmartVPN (RESTART FAILED)")
				}
				t.clearBusy()
			}()

		case <-t.openCfg.ClickedCh:
			_ = exec.Command("open", config.DefaultConfigPath()).Start()

		case <-t.openDir.ClickedCh:
			_ = exec.Command("open", config.DefaultConfigDir()).Start()

		case <-t.quit.ClickedCh:
			systray.Quit()
			return
		}
	}
}

func (t *TrayController) markBusy(label string) {
	t.busy = true
	t.busyLabel = label
	t.title.SetTitle(fmt.Sprintf("SmartVPN (%s)", label))
	// Avoid double-click spamming
	t.startAll.Disable()
	t.stopAll.Disable()
	t.restartAll.Disable()
}

func (t *TrayController) clearBusy() {
	t.busy = false
	t.busyLabel = ""
	// Let the periodic refresher recompute title/buttons/icon
	t.refreshMenuAndIcon()
}

// refreshMenuAndIcon:
// - updates per-VPN rows
// - sets title (DOWN/UP/DEGRADED unless busy)
// - shows/hides Start vs Stop/Restart
// - flips tray icon: iconOn if ANY VPN is running, iconOff if NONE
func (t *TrayController) refreshMenuAndIcon() {
	status := t.o.Status()

	// Update per-VPN rows & compute aggregates
	total := len(status)
	running := 0
	for _, s := range status {
		if item, ok := t.vpnStatusItem[s.Name]; ok {
			if s.Active {
				item.SetTitle(fmt.Sprintf("%s — Running", s.Name))
				running++
			} else {
				item.SetTitle(fmt.Sprintf("%s — Stopped", s.Name))
			}
		} else {
			// Entry may not exist (e.g., config changed) – ignore silently
			if s.Active {
				running++
			}
		}
	}

	// While busy, keep transitional title; do not change buttons here
	if t.busy {
		return
	}

	// Icon: green (on) if any VPN is running; red/gray (off) if none
	if running > 0 {
		systray.SetIcon(iconOn)
	} else {
		systray.SetIcon(iconOff)
	}

	// Title + which actions are visible
	switch {
	case total == 0 || running == 0:
		t.title.SetTitle("SmartVPN (DOWN)")
		t.startAll.Show()
		t.stopAll.Hide()
		t.restartAll.Hide()
		t.startAll.Enable()

	case running < total:
		t.title.SetTitle(fmt.Sprintf("SmartVPN (DEGRADED %d/%d)", running, total))
		t.startAll.Hide()
		t.stopAll.Show()
		t.restartAll.Show()
		t.stopAll.Enable()
		t.restartAll.Enable()

	default:
		t.title.SetTitle("SmartVPN (UP)")
		t.startAll.Hide()
		t.stopAll.Show()
		t.restartAll.Show()
		t.stopAll.Enable()
		t.restartAll.Enable()
	}
}
