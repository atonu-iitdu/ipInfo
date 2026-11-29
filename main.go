package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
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
}

func splitHostPort(addr string) (string, string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, ""
	}
	return host, port
}

func requestIPs(r *http.Request) ipInfo {
	remoteHost, remotePort := splitHostPort(r.RemoteAddr)

	localAddr := ""
	if v := r.Context().Value(localAddrKey); v != nil {
		localAddr, _ = v.(string)
	}
	localHost, localPort := splitHostPort(localAddr)

	return ipInfo{
		Method:     r.Method,
		Path:       r.URL.RequestURI(),
		SourceIP:   remoteHost,
		SourcePort: remotePort,
		DestIP:     localHost,
		DestPort:   localPort,
		RemoteAddr: r.RemoteAddr,
		LocalAddr:  localAddr,
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	info := requestIPs(r)

	log.Printf("src=%s dst=%s method=%s path=%s", info.RemoteAddr, info.LocalAddr, info.Method, info.Path)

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
