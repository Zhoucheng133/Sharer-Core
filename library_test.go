//go:build cgo

package main

import (
	"net"
	"net/http"
	"testing"
	"time"

	"sharer-core/utils"
)

func TestLibraryLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(StopServer)
	for _, mask := range []int{0, 4, 5, 7, 8} {
		if startServices("0", dir, utils.Config{}, mask) != -3 {
			t.Fatalf("accepted invalid service mask %d", mask)
		}
	}
	for range 3 {
		if result := startServices("0", dir, utils.Config{}, 1); result != 0 {
			t.Fatalf("start returned %d", result)
		}
		if startServices("0", dir, utils.Config{}, 1) != 1 {
			t.Fatal("duplicate start")
		}
		_, port, err := net.SplitHostPort(library.listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		client := http.Client{Timeout: 3 * time.Second}
		res, err := client.Get("http://127.0.0.1:" + port + "/api/auth")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
		StopServer()
		StopServer()
	}
	if startServices("0", dir, utils.Config{}, 1) != 0 {
		t.Fatal("restart")
	}
	StopServer()
}
