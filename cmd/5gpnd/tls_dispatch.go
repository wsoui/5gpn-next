package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/w0ven/5gpn-next/internal/ingress/sniff"
)

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

type connListener struct {
	addr  net.Addr
	conns chan net.Conn
	done  chan struct{}
}

func newConnListener(addr net.Addr) *connListener {
	return &connListener{addr: addr, conns: make(chan net.Conn), done: make(chan struct{})}
}
func (l *connListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *connListener) Close() error {
	select {
	case <-l.done:
	default:
		close(l.done)
	}
	return nil
}
func (l *connListener) Addr() net.Addr { return l.addr }
func (l *connListener) deliver(c net.Conn) bool {
	select {
	case l.conns <- c:
		return true
	case <-l.done:
		_ = c.Close()
		return false
	}
}

// serveSharedHTTPS routes the panel's own SNI to panelTLS and every other
// ClientHello to the DNS takeover handler. Both services can then use :443.
func serveSharedHTTPS(ctx context.Context, addr, panelHost string, panelTLS *tls.Config, panel *http.Server, takeover interface {
	ServeConn(context.Context, net.Conn)
}) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("监听共享 HTTPS 入口 %s 失败: %w", addr, err)
	}
	defer ln.Close()
	pl := newConnListener(ln.Addr())
	defer pl.Close()
	go func() { _ = panel.Serve(tls.NewListener(pl, panelTLS)) }()
	go func() { <-ctx.Done(); _ = ln.Close(); _ = pl.Close() }()
	panelHost = strings.TrimSuffix(strings.ToLower(panelHost), ".")
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func(c net.Conn) {
			_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
			br := bufio.NewReaderSize(c, 16*1024)
			sni, err := sniff.PeekSNI(br)
			if err != nil {
				_ = c.Close()
				return
			}
			_ = c.SetReadDeadline(time.Time{})
			wrapped := &bufferedConn{Conn: c, r: br}
			if strings.TrimSuffix(strings.ToLower(sni), ".") == panelHost {
				pl.deliver(wrapped)
				return
			}
			takeover.ServeConn(ctx, wrapped)
		}(c)
	}
}
