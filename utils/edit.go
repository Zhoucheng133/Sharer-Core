package utils

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
)

const textLimit = 1 << 20

func validText(data []byte) bool {
	if len(data) > textLimit || !utf8.Valid(data) {
		return false
	}
	for _, b := range data {
		if b < 32 && b != '\r' && b != '\n' && b != '\t' && b != '\f' {
			return false
		}
	}
	return true
}

func (s *Server) editText(c fiber.Ctx) error {
	var req struct {
		Path              string
		Original, Content *string
	}
	if !utf8.Valid(c.Body()) || json.Unmarshal(c.Body(), &req) != nil || req.Original == nil || req.Content == nil || !validText([]byte(*req.Content)) {
		return fiber.ErrBadRequest
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	root := current(c).root
	name, err := resolve(root, req.Path)
	if err != nil {
		return err
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
		return fiber.ErrForbidden
	}
	data, err := io.ReadAll(io.LimitReader(f, textLimit+1))
	if err != nil {
		return err
	}
	if !validText(data) {
		return fiber.ErrBadRequest
	}
	if !bytes.Equal(data, []byte(*req.Original)) {
		return fiber.ErrConflict
	}
	// Stage beside the original so failed writes leave it intact.
	tmp := path.Join(path.Dir(name), ".sharer-"+rand.Text())
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = out.WriteString(*req.Content)
	if err == nil {
		err = out.Chmod(info.Mode().Perm())
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = root.Rename(tmp, name); err != nil {
		return err
	}
	return success(c)
}
