package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var ErrConflicts = errors.New("plan contains conflicts")

type fileOutput struct {
	content []byte
	mode    os.FileMode
}

// Apply checks the entire plan before writing. On conflict it returns the
// unapplied plan. A filesystem failure can leave earlier operations in place.
func (p Plan) Apply() ([]Operation, error) {
	root := newRootSession()
	defer root.close()
	return p.apply(root)
}

func (p Plan) apply(root *rootSession) ([]Operation, error) {
	unlock, err := p.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := p.loadState(); err != nil {
		return nil, err
	}
	outputs := make(map[string]fileOutput)
	ops, err := p.compute(outputs, root)
	if err != nil {
		return nil, err
	}
	for _, op := range ops {
		if op.Status == StatusConflict {
			return ops, ErrConflicts
		}
	}
	for _, op := range ops {
		if root.required(op) && op.Status != StatusUnchanged {
			if err := root.start(); err != nil {
				return nil, fmt.Errorf("%s: %w; no changes applied", op.Target, err)
			}
			break
		}
	}
	if err := p.saveState(); err != nil {
		return nil, err
	}
	for _, op := range ops {
		output := outputs[op.Target]
		if op.Status != StatusUnchanged {
			_, err = root.run(rootRequest{Op: op, Content: output.content, Mode: output.mode, Install: true, Previous: p.state.Targets[op.Target]})
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", op.Action, op.Target, err)
			}
		}
		if err := p.remember(op, output, root); err != nil {
			return nil, fmt.Errorf("recording %s: %w", op.Target, err)
		}
	}
	return ops, nil
}

func install(op Operation, output fileOutput) error {
	if op.Action == ActionMkdir {
		return os.Mkdir(op.Target, 0700)
	}
	if op.Action == ActionSymlink && op.Status == StatusCreate {
		return os.Symlink(op.Source, op.Target)
	}

	// Stage on the destination filesystem. Never open an existing target for
	// writing: it could be a symlink or share an inode with another file.
	dir, err := os.MkdirTemp(filepath.Dir(op.Target), ".dotgen-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, "new")
	switch op.Action {
	case ActionSymlink:
		err = os.Symlink(op.Source, staged)
	case ActionCopy, ActionTemplate:
		err = os.WriteFile(staged, output.content, output.mode)
	default:
		return fmt.Errorf("unsupported action %q", op.Action)
	}
	if err != nil {
		return err
	}
	if op.Status == StatusCreate {
		// Unlike rename, link fails if a destination appeared after inspection.
		return os.Link(staged, op.Target)
	}
	return os.Rename(staged, op.Target)
}
