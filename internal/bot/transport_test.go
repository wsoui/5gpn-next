package bot

import (
	"net/http"
	"testing"
	"time"
)

func TestBotProxyIsIsolated(t *testing.T) {
	t.Setenv("FIVEGPN_BOT_PROXY_URL", "socks5h://botrelay:secret@10.77.77.1:1080")
	original := http.DefaultTransport.(*http.Transport).Proxy
	c := newBotHTTPClient()
	if c.Timeout != 70*time.Second {
		t.Fatal("timeout changed")
	}
	tr := c.Transport.(*http.Transport)
	if tr.TLSClientConfig == nil || len(tr.TLSClientConfig.NextProtos) != 1 || tr.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Fatal("TLS protocol negotiation not isolated")
	}
	if tr.ForceAttemptHTTP2 || tr.TLSNextProto == nil || tr.ResponseHeaderTimeout != 40*time.Second {
		t.Fatal("relay long poll transport settings missing")
	}
	req, _ := http.NewRequest("POST", "https://api.telegram.org/botTEST/getUpdates", nil)
	p, err := tr.Proxy(req)
	if err != nil || p == nil || p.Host != "10.77.77.1:1080" || p.Scheme != "socks5h" {
		t.Fatal("telegram proxy missing")
	}
	req, _ = http.NewRequest("GET", "https://example.com/", nil)
	got, err := tr.Proxy(req)
	var want string
	if original != nil {
		v, e := original(req)
		if e != nil {
			t.Fatal(e)
		}
		if v != nil {
			want = v.String()
		}
	}
	var actual string
	if got != nil {
		actual = got.String()
	}
	if err != nil || actual != want {
		t.Fatal("non telegram route changed")
	}
	if http.DefaultClient.Transport != nil {
		t.Fatal("global client modified")
	}
}

func TestBotProxyUnsetPreservesDefault(t *testing.T) {
	t.Setenv("FIVEGPN_BOT_PROXY_URL", "")
	if newBotHTTPClient().Transport != nil {
		t.Fatal("default changed")
	}
}

func TestBotProxyInvalidFailsClosed(t *testing.T) {
	for _, raw := range []string{"broken", "http://user:password@host:1080", "socks5h://host", "socks5h://host:1080/path"} {
		t.Setenv("FIVEGPN_BOT_PROXY_URL", raw)
		tr := newBotHTTPClient().Transport.(*http.Transport)
		req, _ := http.NewRequest("GET", "https://api.telegram.org/", nil)
		if _, err := tr.Proxy(req); err == nil {
			t.Fatalf("accepted invalid proxy")
		}
	}
}
