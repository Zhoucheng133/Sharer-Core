package utils

import (
	"bytes"
	"errors"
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
		reader := multipart.NewReader(body, params["boundary"])
		// Uploads can run together. Exclude moves and deletes during writes.
		s.writes.RLock()
		defer s.writes.RUnlock()
		base, err := resolve(root, c.Query("path", "/"))
		if err != nil {
			return err
		}
		var created []string
		complete := false
		defer func() {
			if !complete {
				for _, target := range created {
					root.Remove(target)
				}
			}
		}()

		// Folder uploads send each relative path before its file.
		var pending string
		hasDir := false
		for count := 0; ; count++ {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil || count >= 1000 {
				return fiber.ErrBadRequest
			}
			switch part.FormName() {
			case "paths", "directories":
				if !folder || pending != "" || part.FileName() != "" {
					return fiber.ErrBadRequest
				}
				const maxPath = 4096
				data, err := io.ReadAll(io.LimitReader(part, maxPath+1))
				name := string(data)
				if err != nil || len(data) > maxPath || !validRelative(name) {
					return fiber.ErrBadRequest
				}
				if part.FormName() == "paths" {
					pending = name
					continue
				}
				if err := root.MkdirAll(path.Join(base, name), 0755); err != nil {
					return err
				}
				hasDir = true
			case "files":
				name := part.FileName()
				if !validName(name) || (folder && pending == "") {
					return fiber.ErrBadRequest
				}
				if folder {
					name, pending = pending, ""
				}
				target := path.Join(base, name)
				if err := root.MkdirAll(path.Dir(target), 0755); err != nil {
					return err
				}
				if err := writeNew(root, target, part); err != nil {
					if errors.Is(err, io.ErrUnexpectedEOF) {
						return fiber.ErrBadRequest
					}
					return err
				}
				created = append(created, target)
			default:
				return fiber.ErrBadRequest
			}
		}
		if pending != "" || (len(created) == 0 && !hasDir) {
			return fiber.ErrBadRequest
		}
		complete = true
		return success(c)
	}
}
