// SPDX-License-Identifier: MIT

// Command columgo-mcp serves the ColumGo tools over JSON-RPC 2.0 on stdio.
// It has no window, uses only the service layer, and builds without cgo.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/mcp"
	"github.com/nasp2000/columgo/internal/service"
)

// Version is replaced by the build with the commit hash.
var Version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run parses the flags, validates the database and serves one JSON-RPC answer
// per request. Keeping it separate from main lets the executable be tested
// without terminating the test process.
func run(args []string, in io.Reader, out, errOut io.Writer) error {
	initial := i18n.New(i18n.DefaultLang)
	flags := flag.NewFlagSet("columgo-mcp", flag.ContinueOnError)
	flags.SetOutput(errOut)
	lang := flags.String("lang", i18n.DefaultLang, initial.T("mcp.flag.lang"))
	db := flags.String("db", "", initial.T("cli.flag.db"))
	if err := flags.Parse(args); err != nil {
		return err
	}

	cat := i18n.New(*lang)
	path := strings.TrimSpace(*db)
	if path == "" {
		resolved, err := service.DatabasePath()
		if err != nil {
			return serveError(cat, err)
		}
		path = resolved
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New(cat.Tf("cli.db.missing", path))
	}
	if err := mcp.Serve(context.Background(), in, out, mcp.NewServer(path, Version, cat)); err != nil {
		return serveError(cat, err)
	}
	return nil
}

func serveError(cat *i18n.Catalog, err error) error {
	return errors.New(cat.Tf("mcp.serve.failed", err))
}
