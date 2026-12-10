package main

import (
	"flag"
	"fmt"
	"net"
	"path/filepath"
	"strconv"

	"github.com/Chase-Horton/tick/internal/serve"
	"github.com/Chase-Horton/tick/internal/store"
)

// serve runs the API on 127.0.0.1. The token lives next to config.toml, where
// the Windows app reads it.
func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := fs.Int("port", a.cfg.Serve.Port, "")
	host := fs.String("host", "127.0.0.1", "")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	cfgPath, err := store.ConfigPath()
	if err != nil {
		return err
	}
	tokenPath := filepath.Join(filepath.Dir(cfgPath), "serve.token")
	token, err := serve.TokenFile(tokenPath)
	if err != nil {
		return err
	}
	l, err := serve.Listen(net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		return err
	}
	srv, err := serve.New(serve.Options{Store: a.st, Token: token})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "tk serve on http://%s, token in %s\n", l.Addr(), tokenPath)
	return srv.Serve(l)
}
