# SmartVPN Router for macOS (Wails + Auto-Reload)

Go-based multi-VPN domain router for macOS with a tray UI, config auto-reload, and orchestrated VPN/DNS/PF managers.

## Structure
- `cmd/smartvpn/` – Wails entrypoint (tray)
- `internal/app/` – Orchestrator wires all parts, restart/reload logic
- `internal/config/` – YAML loader, default path, fsnotify watcher
- `internal/vpn/` – OpenVPN starter + watchdog (stub stop)
- `internal/dns/` – `/etc/resolver` writer/remover
- `internal/pf/` – `pfctl` placeholder applier
- `config.yml` – example (dev only). After build, config lives in Application Support

## Prerequisites
```bash
xcode-select --install
brew install openvpn
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

## Run (dev)
```bash
go mod tidy
go run cmd/smartvpn/main.go
```

## Build (app)
```bash
wails build
open build/bin/SmartVPN.app
```

## Config Location (after build) & Auto-Reload
- **Path:** `~/Library/Application Support/SmartVPN/config.yml`
- First run seeds an example file there if missing.
- A file watcher auto-reloads & restarts the VPN system when you save changes.
- The tray also has **Reload config.yml** as a manual option.

### Switching profiles
Keep multiple configs in the same dir and copy/symlink to `config.yml`.

## Copilot Prompt
You are extending a macOS smart VPN router written in Go with Wails tray UI.
The app reads `config.yml` from `~/Library/Application Support/SmartVPN/config.yml`, launches multiple OpenVPN tunnels, writes split DNS to `/etc/resolver`, and manages transparent routing via pfctl. Continue by:

1) VPN Manager:
   - Add PID tracking & Stop() using PID or OpenVPN management interface.
   - Parse OpenVPN logs to detect utun interface and DNS server.
   - Expose events/logs for the tray.

2) DNS Manager:
   - Replace loopback nameserver with actual VPN DNS per tunnel/domain.
   - Add Cleanup() to remove resolver files on Stop/Restart.

3) PF Manager:
   - Generate /etc/pf.anchors/smartvpn rules with route-to per utun.
   - Ensure anchor is referenced in /etc/pf.conf (idempotent).
   - Load rules via `pfctl -f /etc/pf.conf` and enable pf.

4) Orchestrator:
   - StartAll: Start VPN, discover utun & DNS, then write /etc/resolver and apply PF.
   - RestartAll: StopAll + cleanup + StartAll.
   - Status: per-VPN state (connected, utun, DNS).

5) Tray:
   - Per-VPN submenu for Start/Stop/Restart, live state, “View Logs…”, “Diagnose”.

6) Watchdog:
   - Use management interface or health checks, backoff policy, tray notifications.

7) Privileged actions:
   - Consider launchd helper or sudoers for openvpn/pfctl/resolver writes.