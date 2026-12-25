package utils

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"golang.org/x/net/webdav"
)

type uploadBodyKey struct{}

// Handler mounts only the requested services on the same listener.
func (s *Server) Handler(web, dav bool) (http.Handler, error) {
	if !web && !dav {
		return nil, errors.New("select at least one service")
	}
	var website http.HandlerFunc
	davPrefix := "/dav"
	if web {
		website = adaptor.FiberApp(s.App)
	} else if s.davAtRoot {
		davPrefix = ""
	}
	var locks webdav.LockSystem
	if dav {
		for name := range s.accounts {
			if strings.Contains(name, ":") {
				return nil, errors.New("WebDAV usernames cannot contain ':'")
			}
		}
		locks = webdav.NewMemLS()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == davPrefix || strings.HasPrefix(p, davPrefix+"/"):
			if !dav {
				http.NotFound(w, r)
				return
			}
			s.serveDAV(w, r, davPrefix, locks)
		case web:
			// The Fiber adapter buffers request bodies. Pass multipart uploads
			// directly to the existing streaming reader, even above BodyLimit.
			if r.Method == http.MethodPost && (p == "/api/upload" || p == "/api/uploadFolder") {
				r = r.WithContext(context.WithValue(r.Context(), uploadBodyKey{}, r.Body))
				r.Body, r.ContentLength = http.NoBody, 0
			}
			website(w, r)
		default:
			http.NotFound(w, r)
		}
	}), nil
}

func (s *Server) serveDAV(w http.ResponseWriter, r *http.Request, davPrefix string, locks webdav.LockSystem) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	a := s.accounts[""]
	if a == nil {
		name, password, ok := r.BasicAuth()
		a = s.authenticate(name, password)
		if !ok || a == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Sharer WebDAV", charset="UTF-8"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
	}
	if r.URL.Path == davPrefix {
		r.URL.Path = davPrefix + "/"
	}
	switch r.Method {
	case http.MethodOptions:
		if len(a.permissions) == 0 {
			w.Header().Set("Allow", "OPTIONS, GET, HEAD, PROPFIND")
			w.Header().Set("DAV", "1")
			w.Header().Set("MS-Author-Via", "DAV")
			return
		}
	case http.MethodGet, http.MethodHead, "PROPFIND":
	default:
		if len(a.permissions) == 0 {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		s.writes.Lock()
		defer s.writes.Unlock()
		if r.Method == "COPY" || r.Method == "MOVE" {
			dst, err := url.Parse(r.Header.Get("Destination"))
			if err != nil || !strings.HasPrefix(dst.Path, davPrefix+"/") ||
				!validTransfer(a, strings.TrimPrefix(r.URL.Path, davPrefix), strings.TrimPrefix(dst.Path, davPrefix)) {
				http.Error(w, "Invalid destination", http.StatusBadRequest)
				return
			}
		}
	}
	h := webdav.Handler{Prefix: davPrefix, FileSystem: davRoot{a.root}, LockSystem: locks}
	h.ServeHTTP(w, r)
}
