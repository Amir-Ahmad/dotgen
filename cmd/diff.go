package cmd

import "fmt"

type DiffOptions struct{}

func (v *DiffOptions) Run() error {
	fmt.Println("diff: hello world")
	return nil
}
