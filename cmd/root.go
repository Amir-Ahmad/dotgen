package cmd

import "github.com/alecthomas/kong"

type CLI struct {
	Diff    DiffOptions    `cmd:"" help:"Provide a diff"`
	Apply   ApplyOptions   `cmd:"" help:"Apply dotfiles"`
	Version VersionOptions `cmd:"" help:"Display the CLI version"`
}

func Execute() {
	cli := CLI{}
	ctx := kong.Parse(&cli)
	err := ctx.Run()
	ctx.FatalIfErrorf(err)
}
