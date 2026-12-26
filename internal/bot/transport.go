package bot

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// newBotHTTPClient isolates Telegram routing from all other application clients.
// Credentials are supplied through a root-readable systemd EnvironmentFile.
func newBotHTTPClient() *http.Client {
	client := &http.Client{Timeout: 70 * time.Second}
	raw := strings.TrimSpace(os.Getenv("FIVEGPN_BOT_PROXY_URL"))
	if raw == "" {
		return client
	}
	proxyURL, parseErr := url.Parse(raw)
	valid := parseErr == nil && proxyURL != nil && (proxyURL.Scheme == "socks5" || proxyURL.Scheme == "socks5h") && proxyURL.Hostname() != "" && proxyURL.Port() != "" && proxyURL.Path == "" && proxyURL.RawQuery == "" && proxyURL.Fragment == ""
	transport := http.DefaultTransport.(*http.Transport).Clone()
	originalProxy := transport.Proxy
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if strings.EqualFold(req.URL.Hostname(), "api.telegram.org") {
			if !valid {
				return nil, fmt.Errorf("invalid FIVEGPN_BOT_PROXY_URL: expected socks5h://host:port")
			}
			return proxyURL, nil
		}
		if originalProxy != nil {
			return originalProxy(req)
		}
		return nil, nil
	}
	client.Transport = transport
	return client
}
