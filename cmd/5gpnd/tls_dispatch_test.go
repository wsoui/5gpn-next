package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/w0ven/5gpn-next/internal/ingress/sniff"
)

func TestSharedHTTPSRoutesPanelAndTakeoverBySNI(t *testing.T) {
	cert := testTLSCertificate(t)
	panelHost := "console.example.test"
	panel := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	takeover := &recordingTakeover{seen: make(chan string, 1)}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	go func() {
		_ = serveSharedHTTPS(ctx, addr, panelHost, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, panel, takeover)
	}()
	deadline := time.Now().Add(time.Second)
	for {
		c, err := net.DialTimeout("tcp", addr, 20*time.Millisecond)
		if err == nil {
			_ = c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("shared listener did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{ServerName: panelHost, InsecureSkipVerify: true}}
	resp, err := (&http.Client{Transport: tr, Timeout: time.Second}).Get("https://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("panel status=%d", resp.StatusCode)
	}
	tr.CloseIdleConnections()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	client := tls.Client(conn, &tls.Config{ServerName: "www.example.test", InsecureSkipVerify: true})
	_ = client.Handshake() // takeover relays then closes; the SNI routing is the assertion.
	_ = client.Close()
	select {
	case got := <-takeover.seen:
		if got != "www.example.test" {
			t.Fatalf("takeover SNI=%q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("non-panel SNI did not reach takeover")
	}
}

type recordingTakeover struct{ seen chan string }

func (r *recordingTakeover) ServeConn(_ context.Context, c net.Conn) {
	br := bufio.NewReader(c)
	host, err := sniff.PeekSNI(br)
	if err == nil {
		r.seen <- host
	}
	_ = c.Close()
}

func testTLSCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "console.example.test"}, DNSNames: []string{"console.example.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
