package netutil

import (
	"bufio"
	"os"
	"regexp"
)

var (
	reOpened   = regexp.MustCompile(`Opened utun device (utun[0-9]+)`)
	rePreserve = regexp.MustCompile(`Preserving previous TUN/TAP instance:\s*(utun[0-9]+)`)
	reIfconfig = regexp.MustCompile(`/sbin/ifconfig\s+(utun[0-9]+)\s`)
)

// DetectUtunFromLog scans the log and returns the last seen utun name.
func DetectUtunFromLog(logPath string) string {
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	var last string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if m := reOpened.FindStringSubmatch(line); len(m) == 2 {
			last = m[1]
			continue
		}
		if m := rePreserve.FindStringSubmatch(line); len(m) == 2 {
			last = m[1]
			continue
		}
		if m := reIfconfig.FindStringSubmatch(line); len(m) == 2 {
			// sometimes only ifconfig line appears; accept it
			last = m[1]
			continue
		}
	}
	return last
}
