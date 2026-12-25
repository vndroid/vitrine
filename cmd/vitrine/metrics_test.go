package main

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestServeMetrics(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "x 1\n") })
	log := slog.New(slog.DiscardHandler)

	for _, bad := range []string{addr, "8081", "127.0.0.1:99999"} { // in use, no port, no such port
		if _, err := serveMetrics(bad, page, log); err == nil || !strings.HasPrefix(err.Error(), "-metrics-listen: ") {
			t.Errorf("%q: %v", bad, err)
		}
	}

	ln.Close()
	stop, err := serveMetrics(addr, page, log)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "x 1\n" {
		t.Errorf("got %q", body)
	}
	stop()
	if _, err := client.Get("http://" + addr + "/metrics"); err == nil {
		t.Error("still answers after stop")
	}
}
