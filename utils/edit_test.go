package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditText(t *testing.T) {
	const body = `{"path":"/a.txt","original":"hello","content":"你好\r\n"}`
	x, dir := setup(t, Config{})
	name := filepath.Join(dir, "a.txt")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0640); err != nil {
			t.Fatal(err)
		}
	}
	write("hello")
	x.post("edit", body, 200)
	x.post("edit", body, 409)
	if data, err := os.ReadFile(name); err != nil || string(data) != "你好\r\n" {
		t.Fatalf("%q %v", data, err)
	}
	for _, bad := range []string{"\xff", "a\x00b", string(make([]byte, textLimit+1))} {
		write(bad)
		x.post("edit", body, 400)
	}
	write("")
	x.post("edit", `{"path":"/a.txt","original":"","content":"first"}`, 200)
	x.post("edit", `{"path":"/../a.txt","original":"","content":"first"}`, 400)
	reader, _ := setup(t, Config{ReadOnly: true})
	reader.post("edit", body, 403)
}
