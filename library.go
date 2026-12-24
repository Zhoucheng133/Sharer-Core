package main

import "C"
import (
	"log"
	"net"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"sharer-core/utils"
)

var library struct {
	sync.Mutex
	server   *utils.Server
	listener net.Listener
	done     chan struct{}
}

//export StartServer
func StartServer(port, path, users *C.char, readonly *C.int) {
	accounts, err := utils.ParseUsers(C.GoString(users))
	if err != nil {
		log.Print(err)
		return
	}
	if readonly != nil && *readonly != 0 && *readonly != 1 {
		log.Print("readonly must be 0 or 1")
		return
	}
	cfg := utils.Config{Users: accounts, ReadOnly: readonly != nil && *readonly == 1}
	start(C.GoString(port), C.GoString(path), cfg)
}

func start(port, base string, cfg utils.Config) int {
	library.Lock()
	defer library.Unlock()
	if library.server != nil {
		return 1
	}
	srv, err := newServer(base, cfg)
	if err != nil {
		log.Print(err)
		return -1
	}
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		srv.Close()
		log.Print(err)
		return -2
	}
	done := make(chan struct{})
	library.server, library.listener, library.done = srv, ln, done
	go func() {
		defer close(done)
		if err := srv.App.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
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
	library.server.App.ShutdownWithTimeout(5 * time.Second)
	library.listener.Close()
	<-library.done
	library.server.Close()
	library.server, library.listener, library.done = nil, nil, nil
}
