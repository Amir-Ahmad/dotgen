package cmd

import (
	"fmt"

	"github.com/amir-ahmad/dotgen/internal/config"
)

type DiffOptions struct {
	ConfigFile string `short:"c" required:"" help:"Path to config file"`
}

func (o *DiffOptions) Run() error {
	fmt.Println("Running in diff mode")

	conf, err := config.Load(o.ConfigFile)
	if err != nil {
		return err
	}

	fmt.Printf("%+v\n", conf)

	return nil
}
