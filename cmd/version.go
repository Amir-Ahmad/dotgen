package cmd

import "fmt"

type VersionOptions struct{}

func (v *VersionOptions) Run() error {
	fmt.Println("version: hello world")
	return nil
}
