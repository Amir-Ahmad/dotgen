package cmd

import "fmt"

type ApplyOptions struct{}

func (v *ApplyOptions) Run() error {
	fmt.Println("apply: hello world")
	return nil
}
