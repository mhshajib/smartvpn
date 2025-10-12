package vpn

import (
	"context"
	"log"
	"time"
)

// StartWatchdog polls the process and restarts it ONLY when shouldRun()
// returns true. Returns a cancel() you MUST call when stopping.
func StartWatchdog(inst *VPNInstance, interval time.Duration, shouldRun func() bool, restart func() error) (cancel func()) {
	ctx, cancelFn := context.WithCancel(context.Background())

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if !shouldRun() {
					// user doesn't want it up; do nothing
					continue
				}
				if inst.IsRunning() {
					continue
				}
				log.Printf("Watchdog: %s is down, restarting...", inst.Name)
				if err := restart(); err != nil {
					log.Printf("Watchdog: restart failed for %s: %v", inst.Name, err)
				}
			}
		}
	}()

	return cancelFn
}
