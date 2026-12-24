package utils

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func serveFile(download, preview bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		root := current(c).root
		name, err := resolve(root, c.Query("path"))
		if err != nil {
			return err
		}
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return err
		}
		if info.IsDir() {
			file.Close()
			if !download || name == "." {
				return fiber.ErrBadRequest
			}
			return archive(c, root, path.Dir(name), []string{path.Base(name)}, path.Base(name)+".zip")
		}
		if !info.Mode().IsRegular() {
			file.Close()
			return fiber.ErrForbidden
		}
		c.Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
		if preview {
			if data, kind := thumbnail(file); data != nil {
				file.Close()
				c.Set("Content-Type", kind)
				return c.Send(data)
			}
		}
		size, start, end := info.Size(), int64(0), info.Size()-1
		c.Set("Accept-Ranges", "bytes")
		if c.Get("Range") != "" {
			ranges, err := c.Range(size)
			if err != nil || len(ranges.Ranges) == 0 {
				file.Close()
				c.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
				return fiber.ErrRequestedRangeNotSatisfiable
			}
			if len(ranges.Ranges) == 1 {
				start, end = ranges.Ranges[0].Start, ranges.Ranges[0].End
				c.Status(206)
				c.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
			}
		}
		if _, err = file.Seek(start, io.SeekStart); err != nil {
			file.Close()
			return err
		}
		kind := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
		if kind == "" {
			kind = "application/octet-stream"
		}
		c.Set("Content-Type", kind)
		if download {
			c.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
		} else {
			// User-supplied documents must never execute scripts with the app's origin.
			c.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src data:; media-src 'self'; style-src 'unsafe-inline'")
		}
		length := end - start + 1
		stream := struct {
			io.Reader
			io.Closer
		}{io.LimitReader(file, length), file}
		return c.SendStream(stream, int(length))
	}
}

func multiDownload(c fiber.Ctx) error {
	var req selection
	data := c.Query("data")
	if c.Method() == "POST" {
		data = c.FormValue("data")
	}
	if json.Unmarshal([]byte(data), &req) != nil {
		return fiber.ErrBadRequest
	}
	root := current(c).root
	base, err := resolve(root, req.Path)
	if err != nil {
		return err
	}
	if err = checkFiles(root, base, req.Files); err != nil {
		return err
	}
	return archive(c, root, base, req.Files, "files.zip")
}

func archive(c fiber.Ctx, root *os.Root, base string, names []string, filename string) error {
	dir, err := root.OpenRoot(base)
	if err != nil {
		return err
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	// The response can outlive this request. Own the directory and release it on disconnect.
	reader, writer := io.Pipe()
	go func() {
		defer dir.Close()
		writer.CloseWithError(writeArchive(writer, dir.FS(), names))
	}()
	return c.SendStream(reader)
}

func writeArchive(out io.Writer, dir fs.FS, names []string) error {
	zw := zip.NewWriter(out)
	for _, name := range names {
		err := fs.WalkDir(dir, name, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if (!d.IsDir() && !d.Type().IsRegular()) || !validRelative(p) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			h, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			h.Name = p
			if d.IsDir() {
				h.Name += "/"
			} else {
				h.Method = zip.Deflate
			}
			entry, err := zw.CreateHeader(h)
			if err != nil || d.IsDir() {
				return err
			}
			f, err := dir.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(entry, f)
			return err
		})
		if err != nil {
			return err
		}
	}
	return zw.Close()
}
