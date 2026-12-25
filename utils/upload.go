package utils

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"path"

	"github.com/gofiber/fiber/v3"
)

func (s *Server) upload(folder bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		root := current(c).root

		kind, params, err := mime.ParseMediaType(c.Get("Content-Type"))
		if err != nil || kind != "multipart/form-data" || params["boundary"] == "" {
			return fiber.ErrBadRequest
		}
		// Keep large files out of the heap, even for uploads beyond Fiber's JSON limit.
		body, _ := c.Context().Value(uploadBodyKey{}).(io.Reader)
		if body == nil {
			body = c.Request().BodyStream()
		}
		if body == nil {
			body = bytes.NewReader(c.Body())
		}
		form, err := multipart.NewReader(body, params["boundary"]).ReadForm(4 << 20)
		if err != nil {
			return fiber.ErrBadRequest
		}
		defer form.RemoveAll()
		files, paths := form.File["files"], form.Value["paths"]
		dirs := form.Value["directories"]
		if (len(files) == 0 && len(dirs) == 0) || (folder && len(paths) != len(files)) || (!folder && len(dirs) > 0) {
			return fiber.ErrBadRequest
		}
		for _, dir := range dirs {
			if !validRelative(dir) {
				return fiber.ErrBadRequest
			}
		}
		s.writes.Lock()
		defer s.writes.Unlock()
		base, err := resolve(root, c.Query("path", "/"))
		if err != nil {
			return err
		}
		targets := make([]string, len(files))
		for i, file := range files {
			name := file.Filename
			if !validName(name) {
				return fiber.ErrBadRequest
			}
			if folder {
				name = paths[i]
				if !validRelative(name) {
					return fiber.ErrBadRequest
				}
			}
			targets[i] = path.Join(base, name)
			if err = unused(root, targets[i]); err != nil {
				return err
			}
		}
		for _, dir := range dirs {
			if err = root.MkdirAll(path.Join(base, dir), 0755); err != nil {
				return err
			}
		}
		for i, file := range files {
			if err = root.MkdirAll(path.Dir(targets[i]), 0755); err != nil {
				return err
			}
			in, err := file.Open()
			if err != nil {
				return err
			}
			err = writeNew(root, targets[i], in)
			in.Close()
			if err != nil {
				return err
			}
		}
		return success(c)
	}
}
