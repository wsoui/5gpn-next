package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	stateDir = "/var/lib/5gpn-next"
	binPath  = "/usr/local/bin/5gpnd"
	result   = stateDir + "/last-update-result.json"
	service  = "5gpn-next-preview.service"
	maxBin   = 80 << 20
)

var tagRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func main() {
	if len(os.Args) == 8 && os.Args[1] == "execute" && os.Args[7] == "--transaction" {
		if err := validate(os.Args[2:7]); err != nil {
			fail(err.Error())
		}
		execute(os.Args[2:7])
		return
	}
	if len(os.Args) != 8 || os.Args[1] != "schedule" || os.Args[7] != "--transaction" {
		fail("usage: update-helper schedule src fallback from to staging")
	}
	a := os.Args[2:7]
	if err := validate(a); err != nil {
		fail(err.Error())
	}
	unit := fmt.Sprintf("5gpn-next-update-%d", time.Now().UnixNano())
	args := []string{"--quiet", "--collect", "--no-block", "--unit=" + unit,
		"--property=Type=oneshot", "--property=NoNewPrivileges=no", "--property=RestrictSUIDSGID=no",
		"/usr/local/libexec/5gpn-update-helper", "execute"}
	args = append(args, a...)
	args = append(args, "--transaction")
	cmd := exec.Command("/bin/systemd-run", args...)
	if err := cmd.Run(); err != nil {
		fail(err.Error())
	}
}

func validate(a []string) error {
	if len(a) != 5 {
		return fmt.Errorf("invalid update arguments")
	}
	if !strings.HasPrefix(a[0], stateDir+"/update-") || !strings.HasPrefix(a[1], stateDir+"/versions/5gpnd-") || !strings.HasPrefix(a[4], stateDir+"/update-") {
		return fmt.Errorf("invalid update paths")
	}
	for _, tag := range a[2:4] {
		if !tagRE.MatchString(tag) {
			return fmt.Errorf("invalid version tag")
		}
	}
	for _, p := range a {
		if filepath.Clean(p) != p || strings.Contains(p, "..") {
			return fmt.Errorf("invalid update path")
		}
	}
	return nil
}

func execute(a []string) {
	if err := validate(a); err != nil {
		fail(err.Error())
	}
	time.Sleep(5 * time.Second)
	src, fallback, from, to, staging := a[0], a[1], a[2], a[3], a[4]
	if err := install(src); err != nil {
		writeResult("install_failed", from, to)
		_ = os.RemoveAll(staging)
		fail(err.Error())
	}
	_, _ = exec.Command("/bin/systemctl", "restart", service).CombinedOutput()
	time.Sleep(5 * time.Second)
	if active() && version(to) {
		writeResult("success", from, to)
		_ = os.RemoveAll(staging)
		return
	}
	if err := install(fallback); err == nil {
		_, _ = exec.Command("/bin/systemctl", "restart", service).CombinedOutput()
		time.Sleep(5 * time.Second)
		if active() && version(from) {
			writeResult("rolled_back", from, to)
			_ = os.RemoveAll(staging)
			os.Exit(1)
		}
	}
	writeResult("rollback_failed", from, to)
	_ = os.RemoveAll(staging)
	os.Exit(2)
}

func install(src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxBin {
		return fmt.Errorf("invalid update binary")
	}
	tmp := binPath + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, binPath)
}
func active() bool {
	return exec.Command("/bin/systemctl", "is-active", "--quiet", service).Run() == nil
}
func version(want string) bool {
	b, err := exec.Command(binPath, "version").Output()
	return err == nil && strings.TrimSpace(string(b)) == "5gpn-next "+want
}
func writeResult(status, from, to string) {
	b, _ := json.Marshal(map[string]interface{}{"status": status, "from": from, "to": to, "at": time.Now().Unix()})
	_ = os.WriteFile(result, append(b, '\n'), 0o600)
}
func fail(s string) { fmt.Fprintln(os.Stderr, s); os.Exit(2) }
