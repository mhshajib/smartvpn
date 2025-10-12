package config

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// WatchConfigFile watches the active config path (SMARTVPN_CONFIG if set, else ~/.smartvpn/config.yml).
// It debounces events and calls onChange once per save operation.
// Returns a closer you can call to stop the watcher.
func WatchConfigFile(onChange func() error) (func() error, error) {
	// Ensure config dir exists so watching the dir always succeeds.
	if _, err := EnsureConfigDir(); err != nil {
		return nil, err
	}

	// Resolve the path we will watch.
	path := os.Getenv("SMARTVPN_CONFIG")
	if path == "" {
		path = DefaultConfigPath()
	}
	dir := filepath.Dir(path)
	file := filepath.Base(path)

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	// Always watch the directory. This covers create/rename/atomic writes.
	if err := w.Add(dir); err != nil {
		_ = w.Close()
		return nil, err
	}

	stop := make(chan struct{})

	const debounce = 350 * time.Millisecond
	var timer *time.Timer

	trigger := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		timer = time.AfterFunc(debounce, func() {
			if err := onChange(); err != nil {
				log.Printf("config reload error: %v", err)
			} else {
				log.Printf("config reloaded from %s", path)
			}
		})
	}

	go func() {
		for {
			select {
			case <-stop:
				return

			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				// Only react to events for our config file (not the whole dir).
				if filepath.Base(ev.Name) != file {
					continue
				}

				// Common editor patterns: Write, Chmod, Rename, Create
				if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename|fsnotify.Chmod) != 0 {
					trigger()
				}
				// If the file was removed and then re-created, the Create above will cover it.
				// We ignore Remove, because many editors do: write tmp -> rename over the target.

			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("config watcher error: %v", err)
			}
		}
	}()

	closer := func() error {
		close(stop)
		return w.Close()
	}
	return closer, nil
}
