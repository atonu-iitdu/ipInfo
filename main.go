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
	// On OKD this comes from X-Forwarded-For, which the router sets.
	// RemoteAddr stays the router or node address, because the router
	// opens its own TCP connection to the pod.
	ClientIP     string `json:"client_ip"`
	ForwardedFor string `json:"x_forwarded_for,omitempty"`
	XRealIP      string `json:"x_real_ip,omitempty"`
}

func splitHostPort(addr string) (string, string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, ""
	}
	return host, port
}

// forwardedClientIP returns the client address observed by the OpenShift router.
// With the default Append policy the router adds that address at the end of
// X-Forwarded-For. An earlier value can be supplied by the caller and is not
// the address the cluster actually accepted.
func forwardedClientIP(r *http.Request) (xff, xReal, client string) {
	xff = r.Header.Get("X-Forwarded-For")
	xReal = strings.TrimSpace(r.Header.Get("X-Real-IP"))

	if xff != "" {
		parts := strings.Split(xff, ",")
		client = strings.TrimSpace(parts[len(parts)-1])
		return xff, xReal, client
	}
	if xReal != "" {
		return xff, xReal, xReal
	}
	return "", "", ""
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
