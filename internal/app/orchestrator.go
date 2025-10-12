package app

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"smartvpn/internal/config"
	"smartvpn/internal/dns"
	"smartvpn/internal/netutil"
	"smartvpn/internal/routing"
	"smartvpn/internal/vpn"
)

type Orchestrator struct {
	cfg      *config.Config
	vpns     map[string]*vpn.VPNInstance
	desired  map[string]bool   // user-intended state
	cancelWD map[string]func() // watchdog cancel funcs
}

func NewOrchestrator(cfg *config.Config) *Orchestrator {
	return &Orchestrator{
		cfg:      cfg,
		vpns:     make(map[string]*vpn.VPNInstance),
		desired:  make(map[string]bool),
		cancelWD: make(map[string]func()),
	}
}

func isDomain(s string) bool { return net.ParseIP(s) == nil }

// ---------- lifecycle ----------

func (o *Orchestrator) StartAll() error {
	// build instances
	for _, vc := range o.cfg.VPNs {
		if !vc.Enabled {
			log.Printf("VPN %s disabled (skipping)", vc.Name)
			o.desired[vc.Name] = false
			continue
		}
		if _, ok := o.vpns[vc.Name]; !ok {
			o.vpns[vc.Name] = vpn.NewVPNInstanceFromConfig(vc)
		}
		o.desired[vc.Name] = true
	}

	// start and arm watchdogs
	for _, vc := range o.cfg.VPNs {
		if !vc.Enabled {
			continue
		}
		inst := o.vpns[vc.Name]
		if err := inst.Start(); err != nil {
			log.Printf("openvpn start failed for %s: %v", vc.Name, err)
			log.Printf("  Check log: %s", inst.LogFile)
			continue
		}

		// opportunistic immediate apply (may be too early)
		o.applySplitIfEnabled(vc, inst)

		// NEW: wait briefly for utun and apply once deterministically
		go o.waitAndApply(vc, inst)

		// cancel old watchdog if any
		if c, ok := o.cancelWD[vc.Name]; ok && c != nil {
			c()
		}

		// watchdog honors desired[]
		o.cancelWD[vc.Name] = vpn.StartWatchdog(
			inst, 10*time.Second,
			func() bool { return o.desired[vc.Name] },
			func() error {
				if err := inst.Start(); err != nil {
					return err
				}
				// apply after restart as well
				go o.waitAndApply(vc, inst)
				return nil
			},
		)

		// keep reconnect re-applicator
		go o.reapplyOnReconnect(vc, inst)
	}
	return nil
}

func (o *Orchestrator) StopAll() error {
	// flip desired to false so watchdog won't restart
	for name := range o.vpns {
		o.desired[name] = false
		if c, ok := o.cancelWD[name]; ok && c != nil {
			c()
			o.cancelWD[name] = nil
		}
	}

	for name, inst := range o.vpns {
		if err := inst.Stop(); err != nil {
			log.Printf("Stop failed for VPN %s: %v", name, err)
		} else {
			log.Printf("Stopped VPN %s", name)
		}
	}
	return nil
}

func (o *Orchestrator) RestartAll() error {
	if err := o.StopAll(); err != nil {
		return err
	}
	_ = o.ClearSplitRouting()
	// reset desired to enabled set
	for _, vc := range o.cfg.VPNs {
		o.desired[vc.Name] = vc.Enabled
	}
	return o.StartAll()
}

func (o *Orchestrator) ReloadConfig() error {
	newCfg, err := config.LoadConfig("")
	if err != nil {
		return err
	}
	o.cfg = newCfg
	return nil
}

type StatusItem struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func (o *Orchestrator) Status() []StatusItem {
	out := []StatusItem{}
	for name, inst := range o.vpns {
		out = append(out, StatusItem{Name: name, Active: inst.IsRunning()})
	}
	return out
}

func (o *Orchestrator) Info() string {
	return fmt.Sprintf("VPNs: %d", len(o.vpns))
}

// ---------- split routing (auto/manual) ----------

var dnsPushRe = regexp.MustCompile(`PUSH_REPLY.*?dhcp-option[^,]*[, ]+DNS[ =]([0-9.]+)`)

func (o *Orchestrator) getVPNDNS(vc config.VPNConfig, logPath string) string {
	if vc.VPNDNS != "" {
		return vc.VPNDNS
	}
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	var last string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := dnsPushRe.FindStringSubmatch(sc.Text()); len(m) == 2 {
			last = m[1]
		}
	}
	return last
}

func (o *Orchestrator) applySplitIfEnabled(vc config.VPNConfig, inst *vpn.VPNInstance) {
	if !vc.AutoSplit && !vc.AutoDNS {
		return
	}
	utun := netutil.DetectUtunFromLog(inst.LogFile)
	if utun == "" {
		log.Printf("%s: utun not detected yet; will retry on reconnect", vc.Name)
		return
	}
	vpnDNS := o.getVPNDNS(vc, inst.LogFile)

	for _, d := range vc.RouteDomains {
		// domain only; if user configured an IP literal we still only route IPv4
		var (
			ips []string
			err error
		)
		if vpnDNS != "" {
			ips, err = netutil.ResolveIPv4WithDNS(d, vpnDNS)
		} else {
			ips, err = netutil.ResolveIPv4(d)
		}
		if err != nil {
			log.Printf("%s: resolve %s failed: %v", vc.Name, d, err)
			continue
		}
		seen := map[string]bool{}
		for _, ip := range ips {
			if seen[ip] {
				continue
			}
			seen[ip] = true
			// IPv4-only routing
			if err := routing.AddHostRoute(utun, ip); err != nil {
				log.Printf("%s: route add %s via %s error: %v", vc.Name, ip, utun, err)
			} else {
				log.Printf("%s: routed %s via %s", vc.Name, ip, utun)
			}
		}
		if vc.AutoDNS && vpnDNS != "" {
			if err := dns.WriteResolver(d, vpnDNS); err != nil {
				log.Printf("%s: resolver write %s -> %s failed: %v", vc.Name, d, vpnDNS, err)
			} else {
				log.Printf("%s: resolver for %s -> %s written", vc.Name, d, vpnDNS)
			}
		}
	}
}

func (o *Orchestrator) reapplyOnReconnect(vc config.VPNConfig, inst *vpn.VPNInstance) {
	logPath := inst.LogFile
	lastApplied := time.Time{}
	for {
		time.Sleep(3 * time.Second)
		if !inst.IsRunning() {
			return // process gone, end loop
		}
		fi, err := os.Stat(logPath)
		if err != nil {
			continue
		}
		if fi.ModTime().After(lastApplied) {
			b, err := os.ReadFile(logPath)
			if err != nil {
				continue
			}
			lines := strings.Split(string(b), "\n")
			if len(lines) > 200 {
				lines = lines[len(lines)-200:]
			}
			for _, ln := range lines {
				if strings.Contains(ln, "Initialization Sequence Completed") {
					o.applySplitIfEnabled(vc, inst)
					lastApplied = time.Now()
					break
				}
			}
		}
	}
}

// ---- Public hook for tray (manual Apply) ----
func (o *Orchestrator) ApplySplitRouting() error {
	for _, vc := range o.cfg.VPNs {
		if !vc.Enabled {
			continue
		}
		inst, ok := o.vpns[vc.Name]
		if !ok || !inst.IsRunning() {
			continue
		}
		o.applySplitIfEnabled(vc, inst)
	}
	return nil
}

// ---- Clear routes & resolvers ----
func (o *Orchestrator) ClearSplitRouting() error {
	for _, vc := range o.cfg.VPNs {
		for _, d := range vc.RouteDomains {
			if isDomain(d) {
				_ = dns.RemoveResolver(d)
				ips, _ := net.LookupHost(d)
				for i := 0; i < 32; i++ {
					ut := fmt.Sprintf("utun%d", i)
					for _, ip := range ips {
						_ = routing.DelHostRoute(ut, ip)
					}
				}
			}
		}
	}
	return nil
}

// waitAndApply waits briefly for Initialization + utun, then applies split routing once.
func (o *Orchestrator) waitAndApply(vc config.VPNConfig, inst *vpn.VPNInstance) {
	// up to ~20s, checking every 500ms
	for tries := 0; tries < 40; tries++ {
		if !inst.IsRunning() {
			return
		}
		utun := netutil.DetectUtunFromLog(inst.LogFile)
		if utun != "" {
			o.applySplitIfEnabled(vc, inst)
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	log.Printf("%s: utun still not detected after wait; split routing will apply on reconnect", vc.Name)
}
