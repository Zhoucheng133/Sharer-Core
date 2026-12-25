package main

import "C"
import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"sharer-core/utils"
)

var library struct {
	sync.Mutex
	server   *utils.Server
	http     *http.Server
	listener net.Listener
	done     chan struct{}
}

// Keep the original web-only ABI for existing clients.
//
//export StartServer
func StartServer(port, path, users *C.char, readonly *C.int) {
	var ro C.int
	if readonly != nil {
		ro = *readonly
	}
	StartServices(port, path, users, ro, 1)
}

//export StartServices
func StartServices(port, path, users *C.char, readonly, services C.int) C.int {
	accounts, err := utils.ParseUsers(C.GoString(users))
	if err != nil || (readonly != 0 && readonly != 1) {
		return -3
	}
	cfg := utils.Config{Users: accounts, ReadOnly: readonly == 1}
	return C.int(startServices(C.GoString(port), C.GoString(path), cfg, int(services)))
}

func startServices(port, base string, cfg utils.Config, services int) int {
	library.Lock()
	defer library.Unlock()
	if library.server != nil {
		return 1
	}
	// Bit 4 requests the root path and is valid only with WebDAV alone.
	const davAtRoot = 2 | 4
	if (services < 1 || services > 3) && services != davAtRoot {
		return -3
	}
	cfg.DAVAtRoot = services == davAtRoot
	srv, err := newServer(base, cfg)
	if err != nil {
		log.Print(err)
		return -1
	}
	handler, err := srv.Handler(services&1 != 0, services&2 != 0)
	if err != nil {
		srv.Close()
		return -3
	}
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		srv.Close()
		log.Print(err)
		return -2
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second}
	done := make(chan struct{})
	library.server, library.http, library.listener, library.done = srv, server, ln, done
	go func() {
		defer close(done)
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
		}
	}()
	return 0
}

//export StopServer
func StopServer() {
	library.Lock()
	defer library.Unlock()
	if library.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if library.http.Shutdown(ctx) != nil {
		library.http.Close()
	}
	<-library.done
	library.server.Close()
	library.server, library.http, library.listener, library.done = nil, nil, nil, nil
}
