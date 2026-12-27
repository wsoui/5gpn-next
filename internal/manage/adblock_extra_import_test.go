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

func TestAddAdBlockExtraImportsGitHubFileDisabledByDefault(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Default()
	cfg.Gateway.CertFile = filepath.Join(dir, "cert.pem")
	cfg.Gateway.KeyFile = filepath.Join(dir, "key.pem")
	cfg.DNS.Enabled = false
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
	if !strings.Contains(msg, "关闭状态") {
		t.Fatalf("unexpected message: %s", msg)
	}
	if fetchedURL != "https://raw.githubusercontent.com/acme/rules/main/ads.txt" || !strings.HasPrefix(fetchedName, "ad-block-custom-") {
		t.Fatalf("fetch = %s %s", fetchedName, fetchedURL)
	}
	st := m.Status("").AdBlock.Extras
	if len(st) != len(config.AdBlockExtras)+1 || st[len(st)-1].Enabled {
		t.Fatalf("custom extra should be listed and off: %+v", st)
	}
	if _, err := m.SetAdBlockExtra(st[len(st)-1].Key, true); err != nil {
		t.Fatal(err)
	}
	if !m.Cfg.AdBlock.CustomExtras[0].Enabled {
		t.Fatal("custom extra was not enabled")
	}
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rs := range loaded.EffectiveRuleSets() {
		if rs.Name == fetchedName {
			found = true
		}
	}
	if !found {
		t.Fatalf("enabled custom rule absent from effective sets: %+v", loaded.EffectiveRuleSets())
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
	if len(m.Cfg.AdBlock.CustomExtras) != 0 {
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
	if len(cfg.AdBlock.CustomExtras) != 1 {
		t.Fatalf("duplicate import count=%d", len(cfg.AdBlock.CustomExtras))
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
	if len(cfg.AdBlock.RedfruitExtras) != 1 || cfg.AdBlock.RedfruitExtras[0].Name != "红果去广告" || !cfg.AdBlock.RedfruitEnabled {
		t.Fatalf("redfruit rule not categorized/enabled: %+v", cfg.AdBlock.RedfruitExtras)
	}
}

func TestLegacyMergedExtraStatusAndToggle(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.AdBlock.Enabled = true
	cfg.AdBlock.MergedExtras = []config.CustomAdBlockExtra{{Key: "custom-old", Name: "old", URL: "https://raw.githubusercontent.com/acme/rules/main/ads.txt", Enabled: true}}
	m := New(filepath.Join(dir, "config.json"), cfg, policy.New(), egress.NewRegistry())
	m.Reload = func() (*policy.Engine, *egress.Registry, error) { return policy.New(), egress.NewRegistry(), nil }
	m.FetchRuleSet = func(context.Context, string, string) error { return nil }
	status := m.Status("").AdBlock.Extras
	if len(status) != len(config.AdBlockExtras)+1 || !status[len(status)-1].Enabled {
		t.Fatalf("legacy custom rule not shown enabled: %+v", status)
	}
	if _, err := m.SetAdBlockExtra("custom-old", false); err != nil {
		t.Fatal(err)
	}
	if m.Cfg.AdBlock.MergedExtras[0].Enabled {
		t.Fatal("legacy custom rule toggle did not turn off")
	}
}
