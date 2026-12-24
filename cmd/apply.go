package cmd

import "os"

type ApplyOptions PlanOptions

func (o *ApplyOptions) Run() error {
	return (*PlanOptions)(o).run(os.Stdout, true)
}
