package assistant

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/proxy"
)

// Codex receives a local HTTP CONNECT endpoint when the upstream is SOCKS5.
func codexProxy(ctx context.Context, raw string) (string, func(), error) {
	if raw == "" {
		return "", func() {}, nil
	}
	if _, err := Transport(raw); err != nil {
		return "", nil, err
	}
	upstream, _ := url.Parse(raw)
	if upstream.Scheme == "http" || upstream.Scheme == "https" {
		return raw, func() {}, nil
	}
	dialer, err := proxy.FromURL(upstream, &net.Dialer{Timeout: 12 * time.Second})
	if err != nil {
		return "", nil, errors.New("could not configure SOCKS5 for Codex")
	}
	socks, ok := dialer.(proxy.ContextDialer)
	if !ok {
		return "", nil, errors.New("SOCKS5 is unavailable for Codex")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, errors.New("could not start the local Codex proxy")
	}
	proxyCtx, closeProxy := context.WithCancel(ctx)
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Host {
			case "auth.openai.com:443", "chatgpt.com:443", "api.openai.com:443":
			default:
				http.Error(w, "unsupported Codex destination", http.StatusForbidden)
				return
			}
			if r.Method != http.MethodConnect {
				http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
				return
			}
			dialCtx, cancelDial := context.WithTimeout(proxyCtx, 12*time.Second)
			destination, err := socks.DialContext(dialCtx, "tcp", r.Host)
			cancelDial()
			if err != nil {
				http.Error(w, "SOCKS5 connection failed", http.StatusBadGateway)
				return
			}
			defer destination.Close()
			client, buffered, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return
			}
			defer client.Close()
			stop := context.AfterFunc(proxyCtx, func() {
				_ = client.Close()
				_ = destination.Close()
			})
			defer stop()
			if _, err := buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil || buffered.Flush() != nil {
				return
			}
			done := make(chan struct{})
			go func() {
				_, _ = io.Copy(destination, buffered)
				_ = destination.Close()
				close(done)
			}()
			_, _ = io.Copy(client, destination)
			_ = client.Close()
			<-done
		}),
	}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String(), func() {
		closeProxy()
		_ = server.Close()
	}, nil
}
