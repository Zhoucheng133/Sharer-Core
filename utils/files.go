package utils

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"
)

type Item struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	IsDir   bool   `json:"isDir"`
	ModTime int64  `json:"modTime"`
}

type selection struct {
	Path  string   `json:"path"`
	Files []string `json:"files"`
}

func validRelative(name string) bool {
	return name != "." && fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "\\\x00")
}

func validName(name string) bool { return validRelative(name) && !strings.Contains(name, "/") }

// All client paths are slash-separated and relative to the account's open root.
// Disallow symlinks also inside the root to keep copy and move targets unambiguous.
func resolve(root *os.Root, raw string) (string, error) {
	if raw == "/" {
		return ".", nil
	}
	name := strings.TrimSuffix(strings.TrimPrefix(raw, "/"), "/")
	if !validRelative(name) {
		return "", fiber.ErrBadRequest
	}
	prefix := "."
	for part := range strings.SplitSeq(name, "/") {
		prefix = path.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || !(info.IsDir() || info.Mode().IsRegular()) {
			return "", fiber.ErrForbidden
		}
	}
	return name, nil
}

func list(c fiber.Ctx) error {
	var req struct{ Path string }
	if json.Unmarshal(c.Body(), &req) != nil {
		return fiber.ErrBadRequest
	}
	root := current(c).root
	name, err := resolve(root, req.Path)
	if err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), name)
	if err != nil {
		return err
	}
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !(info.IsDir() || info.Mode().IsRegular()) || !validName(entry.Name()) {
			continue
		}
		size := info.Size()
		if info.IsDir() {
			size = 0
		}
		items = append(items, Item{entry.Name(), size, info.IsDir(), info.ModTime().UnixMilli()})
	}
	return c.JSON(fiber.Map{"ok": true, "items": items, "msg": ""})
}

func checkFiles(root *os.Root, base string, names []string) error {
	if len(names) == 0 {
		return fiber.ErrBadRequest
	}
	seen := map[string]bool{}
	for _, name := range names {
		if !validName(name) || seen[name] {
			return fiber.ErrBadRequest
		}
		seen[name] = true
		if _, err := resolve(root, path.Join(base, name)); err != nil {
			return err
		}
	}
	return nil
}

func unused(root *os.Root, name string) error {
	_, err := root.Lstat(name)
	if err == nil {
		return fiber.ErrConflict
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Server) mutate(op string) fiber.Handler {
	return func(c fiber.Ctx) error {
		var req struct {
			selection
			Name, OldName, NewName, From, To string
		}
		if json.Unmarshal(c.Body(), &req) != nil {
			return fiber.ErrBadRequest
		}
		s.writes.Lock()
		defer s.writes.Unlock()
		root := current(c).root
		if op == "copy" || op == "move" {
			req.Path = req.From
		}
		base, err := resolve(root, req.Path)
		if err != nil {
			return err
		}
		switch op {
		case "mkdir":
			if !validName(req.Name) {
				return fiber.ErrBadRequest
			}
			err = root.Mkdir(path.Join(base, req.Name), 0755)
		case "rename":
			if !validName(req.OldName) || !validName(req.NewName) {
				return fiber.ErrBadRequest
			}
			dst := path.Join(base, req.NewName)
			if err = unused(root, dst); err == nil {
				err = root.Rename(path.Join(base, req.OldName), dst)
			}
		case "delete":
			if err = checkFiles(root, base, req.Files); err != nil {
				return err
			}
			for _, name := range req.Files {
				if err = root.RemoveAll(path.Join(base, name)); err != nil {
					return err
				}
			}
		case "copy", "move":
			err = transfer(root, base, req.To, req.Files, op == "move")
		}
		if err != nil {
			return err
		}
		return success(c)
	}
}

func transfer(root *os.Root, from, rawTo string, names []string, move bool) error {
	to, err := resolve(root, rawTo)
	if err != nil {
		return err
	}
	if err = checkFiles(root, from, names); err != nil {
		return err
	}
	// Compare directory identities as well as names on case-insensitive volumes.
	ancestors := []os.FileInfo{}
	for dir := to; ; dir = path.Dir(dir) {
		info, err := root.Stat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fiber.ErrBadRequest
		}
		ancestors = append(ancestors, info)
		if dir == "." {
			break
		}
	}
	for _, name := range names {
		info, err := root.Stat(path.Join(from, name))
		if err != nil {
			return err
		}
		for _, parent := range ancestors {
			if os.SameFile(info, parent) {
				return fiber.ErrConflict
			}
		}
		if err = unused(root, path.Join(to, name)); err != nil {
			return err
		}
	}
	for _, name := range names {
		src, dst := path.Join(from, name), path.Join(to, name)
		if move {
			err = root.Rename(src, dst)
		} else {
			err = copyTree(root, src, dst)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyTree(root *os.Root, src, dst string) error {
	created := false
	err := fs.WalkDir(root.FS(), src, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := dst + strings.TrimPrefix(name, src)
		if d.IsDir() {
			if err = root.Mkdir(target, 0755); err != nil {
				return err
			}
			created = true
			return nil
		}
		if !d.Type().IsRegular() {
			return fiber.ErrForbidden
		}
		in, err := root.Open(name)
		if err != nil {
			return err
		}
		defer in.Close()
		return writeNew(root, target, in)
	})
	if err != nil && created {
		root.RemoveAll(dst)
	}
	return err
}

func writeNew(root *os.Root, name string, in io.Reader) error {
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		root.Remove(name)
	}
	return err
}
