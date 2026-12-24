package main

import (
	"io"
	"testing"
)

func TestCLI(t *testing.T) {
	env := func(string) string { return "" }
	for _, args := range [][]string{
		{"-p", "8081", "-d", "share", "-u", "root:123456", "-u", "Andy:123456:readonly"},
		{"--port=8081", "--dir", "share", "--user", "root:123456:", "--user=Andy:123456:readonly"},
	} {
		opt, err := parseArgs(args, env, io.Discard)
		if err != nil || opt.port != "8081" || opt.dir != "share" || len(opt.config.Users) != 2 {
			t.Fatal(err, opt)
		}
		if opt.config.ReadOnly || opt.config.Users[0].ReadOnly || !opt.config.Users[1].ReadOnly {
			t.Fatal("incorrect permissions")
		}
	}
	for _, args := range [][]string{{"-d", "share", "--readonly"}, {"--dir", "share", "-readonly"}, {"-d", "share", "readonly"}, {"-d", "share", "-r"}} {
		opt, err := parseArgs(args, env, io.Discard)
		if err != nil || !opt.config.ReadOnly || len(opt.config.Users) > 0 {
			t.Fatal(err, opt)
		}
	}
	for _, args := range [][]string{{"-d", "share", "-u", "user"}, {"-d", "share", "-u", "u:p:admin"}, {"-p", "bad", "-d", "share"}, {"-d", "share", "-u", "u:"}} {
		if _, err := parseArgs(args, env, io.Discard); err == nil {
			t.Fatal("accepted invalid arguments")
		}
	}
}
