package manage

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/w0ven/5gpn-next/internal/config"
)

func TestEnsureMihomoRequiresInstallerProvisioning(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("mihomo production path is Linux-only")
	}
	oldPath := mihomoBinaryPath
	mihomoBinaryPath = filepath.Join(t.TempDir(), "mihomo")
	defer func() { mihomoBinaryPath = oldPath }()

	if err := ensureMihomo(); err == nil || !strings.Contains(err.Error(), "未预装") {
		t.Fatalf("missing mihomo should explain installer provisioning, got %v", err)
	}
	if err := os.WriteFile(mihomoBinaryPath, []byte("mihomo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ensureMihomo(); err != nil {
		t.Fatalf("installer-provisioned binary rejected: %v", err)
	}
	if err := os.Chmod(mihomoBinaryPath, 0o775); err != nil {
		t.Fatal(err)
	}
	if err := ensureMihomo(); err == nil || !strings.Contains(err.Error(), "不安全") {
		t.Fatalf("group-writable mihomo should be rejected, got %v", err)
	}
}

func TestMihomoPathIsProvisionedSystemBinary(t *testing.T) {
	if mihomoBinaryPath != "/usr/local/bin/mihomo" {
		t.Fatalf("mihomo path = %q", mihomoBinaryPath)
	}
}

func TestMihomoTemplateIsPreinstalledByRootInstaller(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(b)
	for _, required := range []string{
		"cat > /etc/systemd/system/mihomo-5gpn@.service",
		"User=fivegpn",
		"Group=fivegpn",
		"install -d -o fivegpn -g fivegpn -m 750 /var/lib/mihomo-5gpn",
	} {
		if !strings.Contains(script, required) {
			t.Errorf("installer missing %q", required)
		}
	}
}

// TestFreeLocalPortSkipsOccupied 新出口不能分到仍被别的进程占着的端口，
// 否则联通校验连到的是那个进程。
func TestFreeLocalPortSkipsOccupied(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port
	got, err := freeLocalPort(busy)
	if err != nil {
		t.Fatal(err)
	}
	if got == busy {
		t.Fatalf("分到了被占用的端口 %d", busy)
	}
}

func TestStripMihomoControllerRewritesConfig(t *testing.T) {
	dir := t.TempDir()
	old := egressDir
	egressDir = dir
	defer func() { egressDir = old }()

	if err := os.MkdirAll(filepath.Join(dir, "jp"), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "jp", "config.yaml")
	orig := "socks-port: 7891\nexternal-controller: 127.0.0.1:9095\nproxies:\n\nrules:\n  - MATCH,PROXY\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	var calls []string
	oldCtl := manageMihomoUnit
	manageMihomoUnit = func(operation, unit string) error {
		calls = append(calls, operation+" "+unit)
		return nil
	}
	defer func() { manageMihomoUnit = oldCtl }()

	m := &Manager{Cfg: &config.Config{Egress: []config.EgressConfig{
		{Name: "DIRECT", Type: "direct"},
		{Name: "jp", Type: "socks5", Addr: "127.0.0.1:7891"},
	}}}
	m.StripMihomoController()
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "external-controller") || !strings.Contains(string(b), "socks-port: 7891") ||
		!strings.Contains(string(b), "169.254.0.0/16,REJECT,no-resolve") {
		t.Fatalf("改写结果不对:\n%s", b)
	}
	if len(calls) != 1 || calls[0] != "try-restart mihomo-5gpn@jp.service" {
		t.Fatalf("systemctl 调用 = %v", calls)
	}
	calls = nil
	m.StripMihomoController()
	if len(calls) != 0 {
		t.Fatalf("配置已干净时不应重启: %v", calls)
	}
}
