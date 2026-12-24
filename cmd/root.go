package cmd

import (
	"errors"
	"os"

	"github.com/alecthomas/kong"
	"github.com/amir-ahmad/dotgen/internal/engine"
)

type CLI struct {
	Plan    PlanOptions    `cmd:"" help:"Compute a plan, i.e. dry-run"`
	Apply   ApplyOptions   `cmd:"" help:"Apply dotfiles"`
	Version VersionOptions `cmd:"" help:"Display the CLI version"`
}

func Execute() {
	cli := CLI{}
	ctx := kong.Parse(&cli)
	err := ctx.Run()
	if errors.Is(err, engine.ErrConflicts) {
		os.Exit(2)
	}
	ctx.FatalIfErrorf(err)
}
