package utils

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceSelection(t *testing.T) {
	x, _ := setup(t, Config{ReadOnly: true})
	if _, err := x.s.Handler(false, false); err == nil {
		t.Fatal("empty selection")
	}
	for _, tc := range []struct {
		web, dav          bool
		page, auth, files int
	}{
		{true, false, 200, 200, 404},
		{false, true, 404, 404, 207},
		{true, true, 200, 200, 207},
	} {
		h, err := x.s.Handler(tc.web, tc.dav)
		if err != nil {
			t.Fatal(err)
		}
		check := func(method, target string, want int) *httptest.ResponseRecorder {
			t.Helper()
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest(method, target, nil))
			if res.Code != want {
				t.Fatalf("%+v: %s %s got %d", tc, method, target, res.Code)
			}
			return res
		}
		check("GET", "/", tc.page)
		check("GET", "/api/auth", tc.auth)
		check("PROPFIND", "/dav", tc.files)
		check("PROPFIND", "/dav/", tc.files)
		check("GET", "/davish", 404)
		if tc.dav {
			check("MKCOL", "/dav/test", 403)
			if strings.Contains(check("OPTIONS", "/dav", 200).Header().Get("Allow"), "PUT") {
				t.Fatal("advertised writes for read-only guest")
			}
		}
	}
}

func TestDAVAtRoot(t *testing.T) {
	x, _ := setup(t, Config{DAVAtRoot: true})
	for _, web := range []bool{false, true} {
		h, err := x.s.Handler(web, true)
		if err != nil {
			t.Fatal(err)
		}
		check := func(method, target, dst string, want int) {
			t.Helper()
			req := httptest.NewRequest(method, target, nil)
			if dst != "" {
				req.Header.Set("Destination", dst)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != want {
				t.Fatalf("%s %s got %d, want %d", method, target, res.Code, want)
			}
		}
		if web {
			check("GET", "/", "", 200)
			check("PROPFIND", "/dav", "", 207)
			check("PROPFIND", "/dav/dav", "", 207)
			continue
		}
		check("PROPFIND", "/", "", 207)
		check("PROPFIND", "/dav", "", 404)
		// In root mode, dav is an ordinary folder in the share.
		check("MKCOL", "/dav", "", 201)
		check("PUT", "/file", "", 201)
		check("COPY", "/file", "/dav/copy", 201)
		check("MOVE", "/dav/copy", "/moved", 201)
		check("GET", "/moved", "", 200)
		check("DELETE", "/", "", 405)
	}
}

func TestDAVPermissionsAndFiles(t *testing.T) {
	x, dir := setup(t, Config{Users: []User{
		{Name: "reader", Password: "pw", ReadOnly: true, Root: "team"},
		{Name: "writer", Password: "pw", Root: "team"},
	}})
	h, err := x.s.Handler(true, true)
	if err != nil {
		t.Fatal(err)
	}
	check := func(user, method, target, dst string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, target, nil)
		if user != "" {
			req.SetBasicAuth(user, "pw")
		}
		if dst != "" {
			req.Header.Set("Destination", dst)
		}
		if method == "PUT" {
			req.Body = io.NopCloser(strings.NewReader("hello"))
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s %s got %d: %s", user, method, target, res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	check("", "PROPFIND", "/dav", "", 401)
	check("wrong", "PROPFIND", "/dav", "", 401)
	for _, method := range []string{"PUT", "LOCK", "MKCOL", "COPY", "DELETE", "MOVE", "PROPPATCH"} {
		check("reader", method, "/dav/a", "", 403)
	}
	check("writer", "MKCOL", "/dav/folder/", "", 201)
	check("writer", "PUT", "/dav/folder/a%20b", "", 201)
	if data := check("reader", "GET", "/dav/folder/a%20b", "", 200); data != "hello" {
		t.Fatal(data)
	}
	if data := check("reader", "PROPFIND", "/dav", "", 207); !strings.Contains(data, "/dav/folder/a%20b") {
		t.Fatal(data)
	}
	check("writer", "COPY", "/dav/folder/a%20b", "/davish/x", 400)
	check("writer", "COPY", "/dav/folder/a%20b", "/dav/b", 201)
	check("writer", "MOVE", "/dav/b", "/dav/c", 201)
	if data, err := os.ReadFile(filepath.Join(dir, "team", "c")); err != nil || string(data) != "hello" {
		t.Fatal(err, string(data))
	}
	check("writer", "DELETE", "/dav/c", "", 204)
	check("writer", "DELETE", "/dav", "", 405)
	if err := os.Symlink(dir, filepath.Join(dir, "team", "link")); err == nil {
		check("writer", "GET", "/dav/link/team/folder/a%20b", "", 404)
	}
}

func TestSharedListenerLargeWebUpload(t *testing.T) {
	x, _ := setup(t, Config{})
	h, err := x.s.Handler(true, true)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("files", "sample.bin")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("A"), 5<<20)
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	// Large uploads must work even without a writable temporary directory.
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	req := httptest.NewRequest("POST", "/api/upload", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	res = httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest("GET", "/dav/sample.bin", nil))
	if res.Code != 200 || !bytes.Equal(res.Body.Bytes(), data) {
		t.Fatal(res.Code, res.Body.Len())
	}
}

// Check the destination before delivering the last bytes of the request.
type interruptedUpload struct {
	t       *testing.T
	target  string
	checked bool
}

func (r *interruptedUpload) Read([]byte) (int, error) {
	info, err := os.Stat(r.target)
	if err != nil || info.Size() == 0 {
		r.t.Errorf("expected file data before request finished: %v", err)
	}
	r.checked = true
	return 0, io.ErrUnexpectedEOF
}

func TestInterruptedFolderUpload(t *testing.T) {
	x, dir := setup(t, Config{})
	h, err := x.s.Handler(true, false)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("paths", "team/partial.bin"); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("files", "partial.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(make([]byte, 128<<10)); err != nil {
		t.Fatal(err)
	}
	tail := &interruptedUpload{t: t, target: filepath.Join(dir, "team", "partial.bin")}
	req := httptest.NewRequest("POST", "/api/uploadFolder", io.MultiReader(&body, tail))
	req.Header.Set("Content-Type", form.FormDataContentType())
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if !tail.checked || res.Code != 400 {
		t.Fatalf("interrupted upload: %d, checked=%v", res.Code, tail.checked)
	}
	if _, err := os.Stat(tail.target); !os.IsNotExist(err) {
		t.Fatalf("partial file still present: %v", err)
	}
}
