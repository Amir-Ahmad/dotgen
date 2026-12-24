package cmd

import (
	"errors"
	"os"

	"github.com/alecthomas/kong"
	"github.com/amir-ahmad/dotgen/internal/engine"
)

type CLI struct {
	Plan         PlanOptions    `cmd:"" help:"Compute a plan, i.e. dry-run"`
	Apply        ApplyOptions   `cmd:"" help:"Apply dotfiles"`
	Version      VersionOptions `cmd:"" help:"Display the CLI version"`
	BecomeHelper becomeHelper   `cmd:"" hidden:""`
}

type becomeHelper struct{}

func (becomeHelper) Run() error {
	if os.Geteuid() != 0 {
		return errors.New("become helper requires root privileges")
	}
	return engine.ServeBecome(os.Stdin, os.Stdout)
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
