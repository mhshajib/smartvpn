package vpn

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"smartvpn/internal/config"
)

type VPNInstance struct {
	Name     string
	OVPNPath string
	PidFile  string
	LogFile  string
	Bin      string

	authFile    string
	askpassFile string

	ExtraArgs []string
	Auth      *config.AuthConfig

	Cmd *exec.Cmd
}

func defaultOpenvpnBin() string {
	if b := os.Getenv("SMARTVPN_OPENVPN_BIN"); b != "" {
		return b
	}
	return "openvpn"
}

func NewVPNInstanceFromConfig(vc config.VPNConfig) *VPNInstance {
	runDir := filepath.Join(config.DefaultConfigDir(), "run")
	_ = os.MkdirAll(runDir, 0o755)
	bin := vc.OpenVPNBin
	if bin == "" {
		bin = defaultOpenvpnBin()
	}

	auth := &config.AuthConfig{}
	if vc.Username != "" || vc.Password != "" || vc.KeyPassword != "" {
		auth.Username = vc.Username
		auth.Password = vc.Password
		auth.PrivateKeyPassword = vc.KeyPassword
	}

	return &VPNInstance{
		Name:      vc.Name,
		OVPNPath:  vc.OVPNPath,
		PidFile:   filepath.Join(runDir, fmt.Sprintf("%s.pid", vc.Name)),
		LogFile:   fmt.Sprintf("/tmp/%s.openvpn.log", vc.Name),
		Bin:       bin,
		ExtraArgs: vc.ExtraArgs,
		Auth:      auth,
	}
}

func (v *VPNInstance) writeSecretFile(filename, content string) (string, error) {
	if content == "" {
		return "", nil
	}
	runDir := filepath.Join(config.DefaultConfigDir(), "run")
	_ = os.MkdirAll(runDir, 0o755)
	path := filepath.Join(runDir, filename)
	if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (v *VPNInstance) tailLog() {
	f, err := os.Open(v.LogFile)
	if err != nil {
		return
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > 120 {
		lines = lines[len(lines)-120:]
	}
	for _, l := range lines {
		fmt.Println(l)
	}
}

// Start OpenVPN in the FOREGROUND and write our own PID file.
// This avoids the flaky --daemon PID behavior on macOS.
func (v *VPNInstance) Start() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("OpenVPN needs root on macOS (utun). Use: sudo -E go run cmd/smartvpn/main.go")
	}

	// Clean stale artifacts and prepare a fresh log file
	_ = os.Remove(v.PidFile)
	_ = os.Remove(v.LogFile)
	logF, err := os.OpenFile(v.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	cfgDir := filepath.Dir(v.OVPNPath)
	cfgBase := filepath.Base(v.OVPNPath)

	args := []string{
		"--cd", cfgDir,
		"--config", cfgBase,
		"--pull",
		"--pull-filter", "ignore", "redirect-gateway",
		"--verb", "4",
		"--script-security", "2",
		"--auth-nocache",
		"--log", v.LogFile, // OpenVPN still writes logs itself; we also attach stdout/stderr below.
	}

	// Optional auth pieces (your carrybee profile uses inline cert/key; usually not needed)
	if v.Auth != nil {
		if v.Auth.Username != "" || v.Auth.Password != "" {
			p, err := v.writeSecretFile(fmt.Sprintf("%s.auth", v.Name), v.Auth.Username+"\n"+v.Auth.Password)
			if err != nil {
				return fmt.Errorf("auth file error: %w", err)
			}
			v.authFile = p
			if p != "" {
				args = append(args, "--auth-user-pass", p)
			}
		}
		if v.Auth.PrivateKeyPassword != "" {
			p, err := v.writeSecretFile(fmt.Sprintf("%s.ask", v.Name), v.Auth.PrivateKeyPassword)
			if err != nil {
				return fmt.Errorf("askpass file error: %w", err)
			}
			v.askpassFile = p
			if p != "" {
				args = append(args, "--askpass", p)
			}
		}
		if v.Auth.ProfileID != "" {
			args = append(args, "--setenv", "PROFILE_ID", v.Auth.ProfileID)
		}
	}

	// Extra args from config.yml (respected last)
	if len(v.ExtraArgs) > 0 {
		args = append(args, v.ExtraArgs...)
	}

	cmd := exec.Command(v.Bin, args...)
	// run in foreground, but don't block: Start() and keep PID
	cmd.Stdout = logF
	cmd.Stderr = logF
	v.Cmd = cmd

	if err := cmd.Start(); err != nil {
		fmt.Printf("openvpn start failed (%s): %v\n", v.Name, err)
		fmt.Printf("---- %s (tail) ----\n", v.LogFile)
		v.tailLog()
		fmt.Println("---- end ----")
		return fmt.Errorf("openvpn start failed (%s): %w", v.Name, err)
	}

	// Write our own pid file
	if err := os.WriteFile(v.PidFile, []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o644); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("write pid file failed: %w", err)
	}

	// Small grace period is handled by watchdog/auto-reapply; return success here
	return nil
}

func (v *VPNInstance) Stop() error {
	pid, err := v.readPID()
	if err != nil {
		return err
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	_ = os.Remove(v.PidFile)
	return nil
}

func (v *VPNInstance) readPID() (int, error) {
	data, err := os.ReadFile(v.PidFile)
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if pid <= 0 {
		return 0, errors.New("invalid pid in pidfile")
	}
	return pid, nil
}

func (v *VPNInstance) IsRunning() bool {
	pid, err := v.readPID()
	if err != nil {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if err := proc.Signal(syscall.Signal(0)); err != nil {
		return false
	}
	return true
}
