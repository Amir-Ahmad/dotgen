package e2e

import (
	"errors"
	"os/exec"
	"strconv"
	"testing"

	"github.com/amir-ahmad/dotgen/cmd"
	"github.com/rogpeppe/go-internal/testscript"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"dotgen": cmd.Execute,
	})
}

func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 "testdata/testscripts",
		RequireExplicitExec: true,
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"exitcode": exitCode,
		},
	})
}

// Unlike ! exec, exitcode distinguishes errors (1) from completed plans with conflicts (2).
func exitCode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exitcode code command [args...]")
	}
	err := ts.Exec(args[1], args[2:]...)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || strconv.Itoa(exitErr.ExitCode()) != args[0] {
		ts.Fatalf("expected exit code %s, got %v", args[0], err)
	}
}
