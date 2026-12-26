package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/w0ven/5gpn-next/internal/config"
	"github.com/w0ven/5gpn-next/internal/egress"
	"github.com/w0ven/5gpn-next/internal/policy"
)

func TestAddAdBlockExtraImportsIntoUnifiedAdBlock(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Default()
	cfg.Gateway.CertFile = filepath.Join(dir, "cert.pem")
	cfg.Gateway.KeyFile = filepath.Join(dir, "key.pem")
	cfg.DNS.Enabled = false
	cfg.AdBlock.Enabled = true
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatal(err)
	}
	m := New(cfgPath, cfg, policy.New(), egress.NewRegistry())
	m.Reload = func() (*policy.Engine, *egress.Registry, error) { return policy.New(), egress.NewRegistry(), nil }
	m.RuleSetDir = filepath.Join(dir, "rulesets")
	var fetchedName, fetchedURL string
	m.FetchRuleSet = func(_ context.Context, name, u string) error {
		fetchedName, fetchedURL = name, u
		if err := os.MkdirAll(m.RuleSetDir, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(m.RuleSetDir, name+".list"), []byte("example.com\n"), 0600)
	}
	msg, err := m.AddAdBlockExtra("https://github.com/acme/rules/blob/main/ads.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "并入广告主列表") {
		t.Fatalf("unexpected message: %s", msg)
	}
	if fetchedURL != "https://raw.githubusercontent.com/acme/rules/main/ads.txt" || !strings.HasPrefix(fetchedName, "ad-block-custom-") {
		t.Fatalf("fetch = %s %s", fetchedName, fetchedURL)
	}
	status := m.Status("").AdBlock
	if !status.Enabled || len(status.Extras) == 0 || !status.Extras[0].Merged {
		t.Fatalf("sources should follow the single enabled master: %+v", status)
	}
	found := false
	for _, rs := range m.RuleSetStates() {
		if rs.Name == fetchedName {
			found = true
		}
	}
	if !found {
		t.Fatalf("imported source status missing: %+v", m.RuleSetStates())
	}
	if len(cfg.AdBlock.MergedExtras) != 1 || len(cfg.AdBlock.Extras) != 0 {
		t.Fatalf("import must not create a per-source toggle: %+v", cfg.AdBlock)
	}
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(loaded.AdBlockSources()); got != 2 {
		t.Fatalf("all sources should remain available for refresh status: %d", got)
	}
}

func TestAddAdBlockExtraRejectsUnsafeAndFailedSources(t *testing.T) {
	m := New("", config.Default(), policy.New(), egress.NewRegistry())
	for _, u := range []string{"http://github.com/a/b/blob/main/x", "https://evil.example/a", "https://github.com/a/b/tree/main/x", "https://github.com/a/b/blob/main/x?x=1"} {
		if _, err := m.AddAdBlockExtra(u); err == nil {
			t.Fatalf("accepted invalid URL %q", u)
		}
	}
	m.FetchRuleSet = func(context.Context, string, string) error { return errors.New("no network") }
	if _, err := m.AddAdBlockExtra("https://raw.githubusercontent.com/acme/rules/main/ads.txt"); err == nil {
		t.Fatal("accepted failed download")
	}
	if len(m.Cfg.AdBlock.CustomExtras) != 0 || len(m.Cfg.AdBlock.MergedExtras) != 0 {
		t.Fatal("failed import changed config")
	}
}

func TestAddAdBlockExtraNameFallbackAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	m := New(filepath.Join(dir, "config.json"), cfg, policy.New(), egress.NewRegistry())
	m.Reload = func() (*policy.Engine, *egress.Registry, error) { return policy.New(), egress.NewRegistry(), nil }
	m.RuleSetDir = dir
	m.FetchRuleSet = func(_ context.Context, name, _ string) error {
		return os.WriteFile(filepath.Join(dir, name+".list"), []byte("example.com\n"), 0600)
	}
	_, err := m.AddAdBlockExtra("https://raw.githubusercontent.com/acme/rules/main/list.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.AddAdBlockExtra("https://github.com/acme/rules/blob/main/list.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AdBlock.MergedExtras) != 1 {
		t.Fatalf("duplicate import count=%d", len(cfg.AdBlock.MergedExtras))
	}
}

func TestAddHomeDNSAdblockUsesFriendlyName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	m := New(filepath.Join(dir, "config.json"), cfg, policy.New(), egress.NewRegistry())
	m.Reload = func() (*policy.Engine, *egress.Registry, error) { return policy.New(), egress.NewRegistry(), nil }
	m.RuleSetDir = dir
	m.FetchRuleSet = func(_ context.Context, name, _ string) error {
		return os.WriteFile(filepath.Join(dir, name+".list"), []byte("example.com\n"), 0600)
	}
	if _, err := m.AddAdBlockExtra("https://raw.githubusercontent.com/abclq/home-dns-adblock/main/dist/domains.txt"); err != nil {
		t.Fatal(err)
	}
	if got := cfg.AdBlock.MergedExtras[0].Name; got != "红果去广告" {
		t.Fatalf("custom rule name = %q", got)
	}
}
