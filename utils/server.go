package utils

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/extractors"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/session"
)

type Server struct {
	App       *fiber.App
	accounts  map[string]*account
	sessions  *session.Store
	writes    sync.RWMutex
	davAtRoot bool
}

func NewServer(basePath string, cfg Config, web fs.FS) (*Server, error) {
	s := &Server{davAtRoot: cfg.DAVAtRoot}
	if err := s.setup(basePath, cfg); err != nil {
		s.Close()
		return nil, err
	}
	app := fiber.New(fiber.Config{ErrorHandler: respondError, StreamRequestBody: true, ReadBufferSize: 64 << 10, CaseSensitive: true})
	s.App = app
	app.Use(recover.New())
	sessions, store := session.NewWithStore(session.Config{
		Extractor: extractors.FromCookie("sharer_session"), CookiePath: "/api", CookieHTTPOnly: true,
		CookieSameSite: "Strict", SkipEmptySessions: true,
		IdleTimeout: 24 * time.Hour, AbsoluteTimeout: 24 * time.Hour,
	})
	s.sessions = store
	api := app.Group("/api", sameOrigin, sessions)
	api.Get("/auth", s.auth)
	api.Post("/login", s.login)
	api.Post("/logout", func(c fiber.Ctx) error {
		if err := session.FromContext(c).Destroy(); err != nil {
			return err
		}
		return success(c)
	})

	api.Use(s.authorize)
	api.Post("/list", list)
	api.Get("/raw", serveFile(false, false))
	api.Get("/preview", serveFile(false, true))
	api.Get("/download", serveFile(true, false))
	api.Get("/multidownload", multiDownload)
	api.Post("/multidownload", multiDownload)
	api.Post("/edit", require("upload"), s.editText)
	api.Post("/upload", require("upload"), s.upload(false))
	api.Post("/uploadFolder", require("upload"), s.upload(true))
	api.Post("/mkdir", require("mkdir"), s.mutate("mkdir"))
	api.Post("/rename", require("rename"), s.mutate("rename"))
	api.Post("/del", require("delete"), s.mutate("delete"))
	api.Post("/copy", require("copy"), s.mutate("copy"))
	api.Post("/move", require("move"), s.mutate("move"))
	app.Get("/*", func(c fiber.Ctx) error {
		name := strings.TrimPrefix(c.Path(), "/")
		if name == "" || name == "login" || name == "login/" {
			name = "index.html"
		}
		data, err := fs.ReadFile(web, name)
		if err != nil {
			return fiber.ErrNotFound
		}
		c.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		return c.Send(data)
	})
	return s, nil
}

func (s *Server) Close() {
	for _, a := range s.accounts {
		a.root.Close()
	}
	if s.sessions != nil {
		s.sessions.Storage.Close()
	}
}

func sameOrigin(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	if c.Method() == "POST" {
		if site := c.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			return fiber.ErrForbidden
		}
		if origin := c.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, c.Host()) {
				return fiber.ErrForbidden
			}
		}
	}
	return c.Next()
}

func username(c fiber.Ctx) string {
	name, _ := session.FromContext(c).Get("user").(string)
	return name
}

func (s *Server) auth(c fiber.Ctx) error {
	name := username(c)
	a := s.accounts[name]
	anonymous := s.accounts[""] != nil
	perms := []string{}
	if a != nil {
		perms = a.permissions
	}
	return c.JSON(fiber.Map{
		"ok": true, "useAuth": !anonymous, "username": name,
		"permissions": perms, "readOnly": len(perms) == 0,
	})
}

func (s *Server) authenticate(name, password string) *account {
	a := s.accounts[name]
	if name == "" || a == nil || subtle.ConstantTimeCompare([]byte(a.password), []byte(password)) != 1 {
		return nil
	}
	return a
}

func (s *Server) login(c fiber.Ctx) error {
	var user struct{ Username, Name, Password string }
	if err := json.Unmarshal(c.Body(), &user); err != nil {
		return fiber.ErrBadRequest
	}
	if user.Username == "" {
		user.Username = user.Name
	}
	if s.authenticate(user.Username, user.Password) == nil {
		return fiber.ErrUnauthorized
	}
	sess := session.FromContext(c)
	if err := sess.Reset(); err != nil {
		return err
	}
	sess.Set("user", user.Username)
	return s.auth(c)
}

type accountKey struct{}

func (s *Server) authorize(c fiber.Ctx) error {
	name := username(c)
	a := s.accounts[name]
	// A stale tab must not apply changes to another user's (or guest's) root.
	expected, err := url.QueryUnescape(c.Get("X-Sharer-User"))
	if err != nil || a == nil || (expected != "" && expected != "user="+name) {
		return fiber.ErrUnauthorized
	}
	c.Locals(accountKey{}, a)
	return c.Next()
}

func current(c fiber.Ctx) *account { return c.Locals(accountKey{}).(*account) }

func require(permission string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if !slices.Contains(current(c).permissions, permission) {
			return fiber.ErrForbidden
		}
		return c.Next()
	}
}

func success(c fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true, "msg": ""}) }

func respondError(c fiber.Ctx, err error) error {
	code := 500
	var e *fiber.Error
	switch {
	case errors.As(err, &e):
		code = e.Code
	case errors.Is(err, fs.ErrPermission):
		code = 403
	case errors.Is(err, fs.ErrNotExist):
		code = 404
	case errors.Is(err, fs.ErrExist):
		code = 409
	case errors.Is(err, fs.ErrInvalid):
		code = 400
	}
	return c.Status(code).JSON(fiber.Map{"ok": false, "msg": http.StatusText(code)})
}
