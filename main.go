package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type contextKey string

const localAddrKey contextKey = "localAddr"

type ipInfo struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	SourceIP   string `json:"source_ip"`
	SourcePort string `json:"source_port"`
	DestIP     string `json:"destination_ip"`
	DestPort   string `json:"destination_port"`
	RemoteAddr string `json:"remote_addr"`
	LocalAddr  string `json:"local_addr"`
	// ClientIP is the address of the host that sent the request.
	// On OKD the router copies the address it accepted into X-Forwarded-For.
	// An external load balancer is skipped when it is listed in TRUSTED_PROXIES.
	ClientIP     string `json:"client_ip"`
	ForwardedFor string `json:"x_forwarded_for,omitempty"`
	XRealIP      string `json:"x_real_ip,omitempty"`
}

// isTrustedProxy reports whether an address is an external load balancer
// whose hop should be skipped while reading X-Forwarded-For.
var isTrustedProxy = func(string) bool { return false }

func splitHostPort(addr string) (string, string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, ""
	}
	return host, port
}

func newTrustedMatcher(raw string) func(string) bool {
	var ips []string
	var nets []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(part); err == nil {
			nets = append(nets, network)
			continue
		}
		ips = append(ips, part)
	}
	return func(ip string) bool {
		for _, trusted := range ips {
			if ip == trusted {
				return true
			}
		}
		parsed := net.ParseIP(ip)
		if parsed == nil {
			return false
		}
		for _, network := range nets {
			if network.Contains(parsed) {
				return true
			}
		}
		return false
	}
}

// clientFromForwarded walks X-Forwarded-For from the right.
// The OpenShift router appends the address it accepted. When that address is
// the external load balancer, the preceding value is the original client.
func clientFromForwarded(xff string) string {
	var hops []string
	for _, part := range strings.Split(xff, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			hops = append(hops, part)
		}
	}
	for i := len(hops) - 1; i >= 0; i-- {
		if !isTrustedProxy(hops[i]) {
			return hops[i]
		}
	}
	if len(hops) == 0 {
		return ""
	}
	return hops[0]
}

func forwardedClientIP(r *http.Request) (xff, xReal, client string) {
	xff = r.Header.Get("X-Forwarded-For")
	xReal = strings.TrimSpace(r.Header.Get("X-Real-IP"))

	if xff != "" {
		return xff, xReal, clientFromForwarded(xff)
	}
	if xReal != "" && !isTrustedProxy(xReal) {
		return xff, xReal, xReal
	}
	return xff, xReal, ""
}

func requestIPs(r *http.Request) ipInfo {
	remoteHost, remotePort := splitHostPort(r.RemoteAddr)

	localAddr := ""
	if v := r.Context().Value(localAddrKey); v != nil {
		localAddr, _ = v.(string)
	}
	localHost, localPort := splitHostPort(localAddr)

	xff, xReal, client := forwardedClientIP(r)
	if client == "" {
		client = remoteHost
	}

	return ipInfo{
		Method:       r.Method,
		Path:         r.URL.RequestURI(),
		SourceIP:     remoteHost,
		SourcePort:   remotePort,
		DestIP:       localHost,
		DestPort:     localPort,
		RemoteAddr:   r.RemoteAddr,
		LocalAddr:    localAddr,
		ClientIP:     client,
		ForwardedFor: xff,
		XRealIP:      xReal,
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	info := requestIPs(r)

	log.Printf("client=%s src=%s dst=%s xff=%q method=%s path=%s", info.ClientIP, info.RemoteAddr, info.LocalAddr, info.ForwardedFor, info.Method, info.Path)

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(info); err != nil {
		log.Printf("write response: %v", err)
	}
}

func main() {
	addr := ":8080"
	if v := os.Getenv("LISTEN_ADDR"); v != "" {
		addr = v
	}
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		isTrustedProxy = newTrustedMatcher(v)
		log.Printf("trusted proxies: %s", v)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", handler)

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, localAddrKey, c.LocalAddr().String())
		},
	}

	log.Printf("listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
