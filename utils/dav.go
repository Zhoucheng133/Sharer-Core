package utils

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/net/webdav"
)

// Use the same open directory and path rules as the web account. webdav.Dir
// follows symlinks and cannot provide the confinement of os.Root.
type davRoot struct{ root *os.Root }

func (d davRoot) name(raw string, create bool) (string, error) {
	name, err := resolve(d.root, raw)
	if errors.Is(err, fiber.ErrForbidden) || errors.Is(err, fiber.ErrBadRequest) {
		return "", os.ErrPermission
	}
	if create && errors.Is(err, os.ErrNotExist) {
		parent, base := path.Split(raw)
		if !validName(base) || !strings.HasPrefix(raw, "/") {
			return "", os.ErrInvalid
		}
		if _, err := resolve(d.root, parent); err != nil {
			return "", err
		}
		return strings.TrimPrefix(raw, "/"), nil
	}
	return name, err
}

func (d davRoot) Stat(_ context.Context, raw string) (os.FileInfo, error) {
	name, err := d.name(raw, false)
	if err != nil {
		return nil, err
	}
	return d.root.Stat(name)
}

func (d davRoot) OpenFile(_ context.Context, raw string, flag int, perm os.FileMode) (webdav.File, error) {
	name, err := d.name(raw, flag&os.O_CREATE != 0)
	if err != nil {
		return nil, err
	}
	return d.root.OpenFile(name, flag, perm)
}

func (d davRoot) Mkdir(_ context.Context, raw string, perm os.FileMode) error {
	name, err := d.name(strings.TrimSuffix(raw, "/"), true)
	if err != nil {
		return err
	}
	return d.root.Mkdir(name, perm)
}

func (d davRoot) RemoveAll(_ context.Context, raw string) error {
	name, err := d.name(raw, false)
	if err != nil {
		return err
	}
	if name == "." {
		return os.ErrInvalid
	}
	return d.root.RemoveAll(name)
}

func (d davRoot) Rename(_ context.Context, oldName, newName string) error {
	src, err := d.name(oldName, false)
	if err != nil {
		return err
	}
	dst, err := d.name(strings.TrimSuffix(newName, "/"), true)
	if err != nil {
		return err
	}
	if src == "." || dst == "." {
		return os.ErrInvalid
	}
	return d.root.Rename(src, dst)
}

// Check both directions before WebDAV overwrites a destination. On case-insensitive
// volumes two different paths can refer to the same directory.
func validTransfer(a *account, src, dst string) bool {
	d := davRoot{a.root}
	from, err := d.name(src, false)
	if err != nil || from == "." {
		return false
	}
	to, err := d.name(strings.TrimSuffix(dst, "/"), true)
	if err != nil || to == "." {
		return false
	}
	contains := func(parent, child string) bool {
		info, err := a.root.Stat(parent)
		if err != nil {
			return false
		}
		for ; child != "."; child = path.Dir(child) {
			if item, err := a.root.Stat(child); err == nil && os.SameFile(info, item) {
				return true
			}
		}
		return false
	}
	return !contains(from, to) && !contains(to, from)
}
