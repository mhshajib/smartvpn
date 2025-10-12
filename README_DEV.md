## Dev prompt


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
