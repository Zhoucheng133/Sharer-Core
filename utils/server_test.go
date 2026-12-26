package utils

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/gofiber/fiber/v3"
)

type client struct {
	*testing.T
	s      *Server
	cookie *http.Cookie
}

func setup(t *testing.T, cfg Config) (*client, string) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "team"), 0755); err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(dir, cfg, fstest.MapFS{"index.html": {Data: []byte("app")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return &client{t, s, nil}, dir
}

func (x *client) send(req *http.Request, want int) []byte {
	x.Helper()
	if x.cookie != nil {
		req.AddCookie(x.cookie)
	}
	resp, err := x.s.App.Test(req, fiber.TestConfig{Timeout: 0})
	if err != nil {
		x.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		x.Fatal(err)
	}
	if resp.StatusCode != want {
		x.Fatalf("%s: expected %d, got %d: %.200s", req.URL, want, resp.StatusCode, data)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "sharer_session" {
			x.cookie = c
		}
	}
	return data
}

func (x *client) get(target string, want int) []byte {
	x.Helper()
	return x.send(httptest.NewRequest("GET", target, nil), want)
}

func (x *client) post(op, body string, want int) []byte {
	x.Helper()
	req := httptest.NewRequest("POST", "/api/"+op, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	return x.send(req, want)
}

func TestAccess(t *testing.T) {
	users, err := ParseUsers(`[{"name":"reader","password":"pw","readonly":true},{"name":"member","root":"team","password":"pw"}]`)
	if err != nil {
		t.Fatal(err)
	}
	x, dir := setup(t, Config{Users: users})
	if string(x.get("/", 200)) != "app" {
		t.Fatal("missing frontend")
	}
	x.post("list", `{"path":"/"}`, 401)
	x.get("/api/raw?path=x&token=ignored", 401)
	x.post("login", `{"username":"reader","password":"wrong"}`, 401)
	x.post("login", `{"username":"reader","password":"pw"}`, 200)
	if x.cookie == nil || !x.cookie.HttpOnly || x.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie: %+v", x.cookie)
	}
	old := x.cookie
	x.post("list", `{"path":"/"}`, 200)
	for _, op := range []string{"upload", "uploadFolder", "copy", "move", "rename", "mkdir", "del"} {
		x.post(op, "{}", 403)
	}
	x.post("login", `{"username":"member","password":"pw"}`, 200)
	if old.Value == x.cookie.Value {
		t.Fatal("session was not rotated")
	}
	x.post("mkdir", `{"path":"/","name":"child"}`, 200)
	if _, err = os.Stat(filepath.Join(dir, "team", "child")); err != nil {
		t.Fatal(err)
	}
	x.post("del", `{"path":"/","files":["child"]}`, 200)
	x.post("list", `{"path":"/../"}`, 400)
	current := x.cookie
	x.cookie = old
	x.post("list", `{"path":"/"}`, 401)
	x.cookie = current
	x.post("logout", "{}", 200)
	x.cookie = current
	x.post("list", `{"path":"/"}`, 401)
}

func TestGlobalReadOnly(t *testing.T) {
	for _, users := range [][]User{nil, {{Name: "editor", Password: "pw"}, {Name: "reader", Password: "pw", ReadOnly: true}}} {
		x, _ := setup(t, Config{Users: users, ReadOnly: true})
		if len(users) > 0 {
			x.post("list", `{"path":"/"}`, 401)
			x.post("login", `{"username":"editor","password":"pw"}`, 200)
		}
		x.post("list", `{"path":"/"}`, 200)
		for _, op := range []string{"upload", "uploadFolder", "copy", "move", "rename", "mkdir", "del"} {
			x.post(op, "{}", 403)
		}
	}
}

func (x *client) upload(name string, data []byte, want int) {
	x.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	w.WriteField("paths", name)
	part, err := w.CreateFormFile("files", "file")
	if err != nil {
		x.Fatal(err)
	}
	part.Write(data)
	w.Close()
	req := httptest.NewRequest("POST", "/api/uploadFolder?path=/", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	x.send(req, want)
}

func TestFiles(t *testing.T) {
	x, dir := setup(t, Config{})
	x.upload("../outside", nil, 400)
	x.upload("team/a+%.txt", []byte("abcdef"), 200)
	x.upload("team/a+%.txt", nil, 409)
	x.upload("large", make([]byte, 5<<20), 200)
	var list struct{ Items []Item }
	if err := json.Unmarshal(x.post("list", `{"path":"/team/"}`, 200), &list); err != nil || len(list.Items) != 1 || list.Items[0].ModTime <= 0 || list.Items[0].Size != 6 {
		t.Fatal(list, err)
	}
	req := httptest.NewRequest("GET", "/api/raw?path=/team/a%2B%25.txt", nil)
	req.Header.Set("Range", "bytes=1-3")
	if string(x.send(req, 206)) != "bcd" {
		t.Fatal("range mismatch")
	}
	x.post("copy", `{"from":"/","to":"/team","files":["team"]}`, 409)
	x.post("mkdir", `{"path":"/","name":"dest"}`, 200)
	x.post("copy", `{"from":"/","to":"/dest","files":["team"]}`, 200)
	x.post("rename", `{"path":"/dest","oldName":"team","newName":"copy"}`, 200)
	x.post("move", `{"from":"/dest","to":"/","files":["copy"]}`, 200)
	for _, p := range []string{"/api/download?path=/team", "/api/multidownload?data=" + url.QueryEscape(`{"path":"/","files":["team","copy"]}`)} {
		data := x.get(p, 200)
		r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.File) < 2 || r.File[1].Name != "team/a+%.txt" {
			t.Fatal(r.File)
		}
	}
	x.post("del", `{"path":"/","files":["copy","dest"]}`, 200)
	x.post("del", `{"path":"/","files":[".."]}`, 400)
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "linked")); err == nil {
		x.post("list", `{"path":"/linked"}`, 403)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 400, 200)))
	x.upload("image.png", buf.Bytes(), 200)
	cfg, err := png.DecodeConfig(bytes.NewReader(x.get("/api/preview?path=/image.png", 200)))
	if err != nil || cfg.Width != 150 || cfg.Height != 75 {
		t.Fatal(cfg, err)
	}
}

func TestConfigurationAndScope(t *testing.T) {
	for _, input := range []string{`{}`, `null`, `[{"username":"unexpected"}]`, `[]{}`, `[{"readonly":1}]`} {
		if _, err := ParseUsers(input); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	for _, input := range []string{"", "[]"} {
		users, err := ParseUsers(input)
		if err != nil || len(users) != 0 {
			t.Fatal(input, err)
		}
	}
	for _, input := range []string{
		`[{"name":"a","password":"p","root":"../"}]`,
		`[{"name":"a","password":"p"},{"name":"a","password":"p"}]`,
		`[{}]`,
	} {
		users, err := ParseUsers(input)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := NewServer(t.TempDir(), Config{Users: users}, nil); err == nil {
			s.Close()
			t.Errorf("accepted %s", input)
		}
	}
	x, dir := setup(t, Config{Users: []User{{Name: "a", Password: "p", ReadOnly: true, Root: "team"}}})
	x.post("login", `{"username":"a","password":"p"}`, 200)
	if err := os.WriteFile(filepath.Join(dir, "private"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	x.get("/api/download?path=/private", 404)
	x.get("/api/preview?path=/private", 404)
	x.post("mkdir", `{"path":"/","name":"other"}`, 403)
	req := httptest.NewRequest("POST", "/api/list", bytes.NewBufferString(`{"path":"/"}`))
	req.Header.Set("Origin", "https://other.invalid")
	x.send(req, 403)
}

func TestUpload(t *testing.T) {
	x, dir := setup(t, Config{Users: []User{{Name: "writer", Password: "pass"}}})
	x.post("login", `{"username":"writer","password":"pass"}`, 200)

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("files", "a+b.txt")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("hello"))
	writer.Close()
	req := httptest.NewRequest("POST", "/api/upload?path=/team", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	x.send(req, 200)
	data, err := os.ReadFile(filepath.Join(dir, "team", "a+b.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatal(err)
	}
}
