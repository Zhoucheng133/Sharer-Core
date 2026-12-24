package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"sharer-core/utils"

	"github.com/gofiber/fiber/v3"
)

//go:embed frontend/dist
var assets embed.FS

func newServer(base string, cfg utils.Config) (*utils.Server, error) {
	web, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return nil, err
	}
	return utils.NewServer(base, cfg, web)
}

type options struct {
	host, port, dir string
	config          utils.Config
}

func parseArgs(args []string, getenv func(string) string, out io.Writer) (options, error) {
	var opt options
	flags := flag.NewFlagSet("sharer-core", flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() {
		fmt.Fprintln(out, `Usage: sharer-core -d <directory> [-p 8080] [-u name:password[:readonly]]... [--readonly]
  -p, --port       Port (default 8080)
  -d, --dir        directory
  -u, --user       name:password[:readonly] (repeat for multiple users, omit for anonymous access)
  -r, --readonly   Force read-only access for all users and guests
      --host       Listen address (default all interfaces)`)
	}
	port := getenv("PORT")
	if port == "" {
		port = "8080"
	}
	for _, key := range []string{"p", "port"} {
		flags.StringVar(&opt.port, key, port, "Port")
	}
	for _, key := range []string{"d", "dir"} {
		flags.StringVar(&opt.dir, key, getenv("SHARE_DIR"), "directory")
	}
	flags.StringVar(&opt.host, "host", getenv("SHARE_HOST"), "Listen address")
	var users []string
	for _, key := range []string{"u", "user"} {
		flags.Func(key, "name:password[:readonly]", func(value string) error {
			users = append(users, value)
			return nil
		})
	}
	var readonly bool
	if raw := getenv("READONLY"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return opt, errors.New("READONLY must be true, false, 1 or 0")
		}
		readonly = value
	}
	flags.BoolVar(&opt.config.ReadOnly, "r", readonly, "Read only")
	flags.BoolVar(&opt.config.ReadOnly, "readonly", readonly, "Read only")
	if err := flags.Parse(args); err != nil {
		return opt, err
	}
	if flags.NArg() == 1 && flags.Arg(0) == "readonly" {
		opt.config.ReadOnly = true
	} else if flags.NArg() != 0 {
		return opt, errors.New("Unexpected arguments. Run --help for usage.")
	}
	if opt.dir == "" {
		return opt, errors.New("Specify a directory with -d or --dir")
	}
	if _, err := strconv.ParseUint(opt.port, 10, 16); err != nil {
		return opt, errors.New("Invalid port")
	}
	for _, value := range users {
		fields := strings.Split(value, ":")
		if len(fields) < 2 || len(fields) > 3 || fields[0] == "" || fields[1] == "" || (len(fields) == 3 && fields[2] != "" && fields[2] != "readonly") {
			return opt, errors.New("Expected name:password or name:password:readonly")
		}
		opt.config.Users = append(opt.config.Users, utils.User{Name: fields[0], Password: fields[1], ReadOnly: len(fields) == 3 && fields[2] == "readonly"})
	}
	if len(users) == 0 {
		if raw := getenv("SHARER_USERS"); raw != "" {
			accounts, err := utils.ParseUsers(raw)
			if err != nil {
				return opt, err
			}
			opt.config.Users = accounts
		} else if name, password := getenv("USERNAME"), getenv("PASSWORD"); name != "" || password != "" {
			// Preserve the original single-user Docker environment.
			opt.config.Users = []utils.User{{Name: name, Password: password}}
		}
	}
	return opt, nil
}

func main() {
	opt, err := parseArgs(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	srv, err := newServer(opt.dir, opt.config)
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()
	ln, err := net.Listen("tcp", net.JoinHostPort(opt.host, opt.port))
	if err != nil {
		log.Fatal(err)
	}
	if opt.host != "" {
		fmt.Printf("Serving at http://%s\n", ln.Addr())
	} else {
		port := ln.Addr().(*net.TCPAddr).Port
		fmt.Printf("Serving at\n➜ http://%s:%d\n➜ http://127.0.0.1:%d\n", utils.GetIp(), port, port)
	}
	if err := srv.App.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
		log.Fatal(err)
	}
}
