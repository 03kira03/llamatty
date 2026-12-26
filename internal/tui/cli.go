// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

// Package tui implements the terminal interface and its event loop.
package tui

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"llamatty/internal/engine"
	"llamatty/internal/profile"

	"github.com/gdamore/tcell/v2"
)

const version = "0.4.2"

type config struct {
	server, modelsDir, model string
	extraDirs                []string
	modelChosen              bool // Explicit --model or picker selection, not the first scan result.
	port, contextSize        int
	address                  string
	portSet, ctxSet          bool
	runtime                  runtimeSettings
}

func parse(args []string, out io.Writer, licenseText string) (config, error) {
	home, _ := os.UserHomeDir()
	c := config{}
	f := flag.NewFlagSet("llamatty", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, "LlamaTTY "+version+"  /  Local GGUF chat and server manager\n\nUsage: llamatty [options]")
		f.PrintDefaults()
	}
	dir := profile.Env("MODELS")
	if dir == "" {
		dir = filepath.Join(profile.Dir(home), "models")
	}
	var dirs []string
	f.Func("models-dir", "recursive GGUF directory (repeatable, defaults to "+dir+")", func(v string) error {
		if v == "" {
			return errors.New("empty folder")
		}
		dirs = append(dirs, v)
		return nil
	})
	f.StringVar(&c.model, "model", "", "select a GGUF file and use its directory")
	f.StringVar(&c.server, "server", profile.Env("SERVER"), "path to llama-server (LLAMATTY_SERVER)")
	f.StringVar(&c.address, "address", "", "API base URL or host:port (remote addresses are client-only)")
	f.IntVar(&c.port, "port", 8080, "override the API port")
	f.IntVar(&c.contextSize, "ctx", 8192, "context size for a managed server")
	ver := f.Bool("version", false, "show version")
	license := f.Bool("license", false, "show AGPL-3.0-only terms and attribution")
	if err := f.Parse(args); err != nil {
		return c, err
	}
	if *license {
		fmt.Fprint(out, licenseText)
		return c, flag.ErrHelp
	}
	if *ver {
		fmt.Fprintf(out, "llamatty %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return c, flag.ErrHelp
	}
	if f.NArg() != 0 {
		return c, fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	f.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			c.portSet = true
		}
		if f.Name == "ctx" {
			c.ctxSet = true
		}
	})
	if c.address != "" {
		if _, _, err := endpoint(c.address); err != nil {
			return c, err
		}
	}
	if c.port < 1 || c.port > 65535 || c.contextSize < 1 {
		return c, errors.New("use a port from 1 to 65535 and a positive context size")
	}
	if len(dirs) == 0 {
		dirs = filepath.SplitList(dir)
	}
	if c.model != "" {
		p, err := engine.ModelPath(c.model)
		if err != nil {
			return c, err
		}
		c.model = p
		c.modelChosen = true
		dirs = append([]string{filepath.Dir(p)}, dirs...)
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		abs, err := engine.LocalPath(dir)
		if err != nil {
			return c, err
		}
		if c.modelsDir == "" {
			c.modelsDir = abs
		} else if c.modelsDir != abs {
			c.extraDirs = append(c.extraDirs, abs)
		}
	}
	if c.modelsDir == "" {
		return c, errors.New("empty model folder")
	}
	return c, nil
}

func Run(args []string, out io.Writer, licenseText string) error {
	c, err := parse(args, out, licenseText)
	if err != nil {
		return err
	}
	s, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	s.EnableMouse(tcell.MouseButtonEvents)
	s.EnablePaste()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	a := newApp(s, c)
	return a.loop(ctx)
}
