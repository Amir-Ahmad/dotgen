package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/amir-ahmad/dotgen/internal/engine"
	"github.com/fatih/color"
)

var statusColours = map[engine.Status]*color.Color{
	engine.StatusRemove:    color.New(color.FgRed),
	engine.StatusCreate:    color.New(color.FgGreen),
	engine.StatusUpdate:    color.New(color.FgYellow),
	engine.StatusUnchanged: color.New(color.FgHiBlack),
	engine.StatusConflict:  color.New(color.FgRed, color.Bold),
}

type PlanOptions struct {
	Force      bool   `help:"Allow replacement of conflicting files and symlinks, never directories"`
	ConfigFile string `short:"c" default:".dotgen/config.yaml" help:"Path to config file"`
}

func (o *PlanOptions) Run() error { return o.run(os.Stdout, false) }

func (o *PlanOptions) run(w io.Writer, apply bool) error {
	path, err := filepath.Abs(o.ConfigFile)
	if err != nil {
		return err
	}
	plan, err := engine.LoadPlan(path)
	if err != nil {
		return err
	}
	plan.Force = o.Force
	var ops []engine.Operation
	if apply {
		ops, err = plan.Apply()
		if errors.Is(err, engine.ErrConflicts) {
			fmt.Fprintln(os.Stderr, "conflicts found; no changes applied")
		} else if err != nil {
			return fmt.Errorf("applying plan: %w", err)
		}
	} else {
		ops, err = plan.Compute()
		if err != nil {
			return fmt.Errorf("computing plan: %w", err)
		}
	}
	base := filepath.Dir(filepath.Dir(path))
	conflicts := false
	for _, op := range ops {
		status := statusColours[op.Status].Sprintf("[%s]", op.Status)
		if op.Become {
			status += "[become]"
		}
		if op.Stale && op.Status == engine.StatusConflict {
			status += "[remove]"
		}
		source := ""
		if op.Source != "" {
			source, err = filepath.Rel(base, op.Source)
			if err != nil {
				return err
			}
			source += " -> "
		}
		if _, err := fmt.Fprintf(w, "%s[%s] %s%s\n", status, op.Action, source, op.Target); err != nil {
			return err
		}
		if op.Status == engine.StatusConflict {
			conflicts = true
		}
	}
	if conflicts {
		return engine.ErrConflicts
	}
	return nil
}
