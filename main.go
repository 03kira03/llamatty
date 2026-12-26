// Copyright (c) 2026 LlamaTTY contributors
// SPDX-License-Identifier: AGPL-3.0-only

// Command llamatty starts the LlamaTTY terminal interface.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"

	"llamatty/internal/tui"
)

//go:embed docs/NOTICE
var notice string

//go:embed LICENSE
var license string

func main() {
	if err := tui.Run(os.Args[1:], os.Stdout, notice+"\n"+license); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "llamatty:", err)
		os.Exit(1)
	}
}
