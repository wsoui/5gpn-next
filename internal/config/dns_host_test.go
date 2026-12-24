package config

import (
	"encoding/json"
	"testing"
)

func TestDNSHostOmittedForLegacyConfig(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"gateway":{"host":"console.example.com"},"dns":{"enabled":true}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.DNS.DoTHostName(cfg.Gateway.Host); got != "console.example.com" {
		t.Fatalf("legacy DNS host fallback = %q", got)
	}
}

func TestDNSHostOverridesGatewayHost(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"gateway":{"host":"console.example.com"},"dns":{"enabled":true,"host":"dns.example.com"}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.DNS.DoTHostName(cfg.Gateway.Host); got != "dns.example.com" {
		t.Fatalf("DNS host = %q", got)
	}
}
