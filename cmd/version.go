package cmd

import (
	"fmt"
	"runtime"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

type VersionOptions struct{}

func (v *VersionOptions) Run() error {
	fmt.Printf("dotgen %s (%s/%s, %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Println("Commit:", commit)
	fmt.Println("Built:", date)
	return nil
}
