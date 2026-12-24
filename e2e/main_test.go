package e2e

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/amir-ahmad/dotgen/cmd"
	"github.com/amir-ahmad/dotgen/internal/engine"
	"github.com/rogpeppe/go-internal/testscript"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"dotgen":      cmd.Execute,
		"fake-become": fakeBecome,
	})
}

// Exercise the real helper protocol without sudo or a privileged test process.
// Only the CLI helper's root check is bypassed, in this test binary.
func fakeBecome() {
	exe, err := exec.LookPath("dotgen")
	if err != nil || len(os.Args) != 3 || os.Args[1] != exe || os.Args[2] != "become-helper" {
		log.Fatalf("unexpected become arguments: %q", os.Args)
	}
	// A second invocation fails unless the script removes the marker.
	if err := os.Mkdir("escalated", 0700); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("DENY_BECOME") != "" {
		log.Fatal("authentication denied")
	}
	if err := os.Setenv("IN_HELPER", "yes"); err != nil {
		log.Fatal(err)
	}
	if err := engine.ServeBecome(os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 "testdata/testscripts",
		RequireExplicitExec: true,
		Condition: func(cond string) (bool, error) {
			if cond == "root" {
				return os.Geteuid() == 0, nil
			}
			return false, fmt.Errorf("unknown condition %q", cond)
		},
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"mode":     checkMode,
			"exitcode": exitCode,
		},
	})
}

func checkMode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: mode 0xxx path")
	}
	info, err := os.Stat(ts.MkAbs(args[1]))
	ts.Check(err)
	if got := fmt.Sprintf("%04o", info.Mode().Perm()); got != args[0] {
		ts.Fatalf("%s: mode %s, want %s", args[1], got, args[0])
	}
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
