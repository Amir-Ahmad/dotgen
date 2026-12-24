package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type deploymentState struct {
	Version int               `json:"version"`
	Targets map[string]record `json:"targets"`
	dirty   bool
}

type record struct {
	Action Action `json:"action"`
	Parent string `json:"parent"`
	Source string `json:"source,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Become bool   `json:"become,omitempty"`
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func absolute(path string) bool { return filepath.IsAbs(path) && filepath.Clean(path) == path }

func (r record) valid() bool {
	if !absolute(r.Parent) {
		return false
	}
	switch r.Action {
	case ActionMkdir:
		return r.Source == "" && r.SHA256 == ""
	case ActionSymlink:
		return absolute(r.Source) && r.SHA256 == ""
	case ActionTemplate, ActionCopy:
		_, err := hex.DecodeString(r.SHA256)
		return r.Source == "" && len(r.SHA256) == 64 && err == nil
	}
	return false
}

// Lock the containing directory, not the state inode (replaced on each save).
func (p Plan) lock() (func(), error) {
	if p.statePath == "" {
		return func() {}, nil
	}
	dir, err := os.Open(filepath.Dir(p.statePath))
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		dir.Close()
		return nil, fmt.Errorf("locking %s: %w", p.statePath, err)
	}
	return func() { dir.Close() }, nil
}

func (p *Plan) loadState() error {
	p.state = &deploymentState{Version: 1, Targets: map[string]record{}}
	if p.statePath == "" {
		return nil
	}
	st, err := os.Lstat(p.statePath)
	if errors.Is(err, fs.ErrNotExist) {
		p.state.dirty = true
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("not a regular state file: %s", p.statePath)
	}
	data, err := os.ReadFile(p.statePath)
	if err != nil {
		return err
	}
	var s deploymentState
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return fmt.Errorf("invalid state %s: %w", p.statePath, err)
	}
	if !json.Valid(data) || s.Version != 1 || s.Targets == nil {
		return fmt.Errorf("invalid or unsupported state %s", p.statePath)
	}
	for path, r := range s.Targets {
		if !absolute(path) || path == "/" || path == p.statePath || !r.valid() {
			return fmt.Errorf("invalid state entry %q in %s", path, p.statePath)
		}
	}
	p.state = &s
	return nil
}

func (p Plan) saveState() error {
	if p.statePath == "" || !p.state.dirty {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(p.statePath), ".dotgen-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(p.state)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), p.statePath); err != nil {
		return err
	}
	p.state.dirty = false
	return nil
}

func (p Plan) remember(op Operation, output fileOutput, root *rootSession) error {
	if p.statePath == "" {
		return nil
	}
	if op.Stale {
		delete(p.state.Targets, op.Target)
	} else {
		reply, err := root.run(rootRequest{Op: op, Resolve: true})
		if err != nil {
			return err
		}
		r := record{Action: op.Action, Become: op.Become, Parent: reply.Parent}
		switch op.Action {
		case ActionSymlink:
			r.Source = filepath.Clean(op.Source)
		case ActionCopy, ActionTemplate:
			r.SHA256 = digest(output.content)
		}
		if p.state.Targets[op.Target] == r {
			return nil
		}
		p.state.Targets[op.Target] = r
	}
	p.state.dirty = true
	return p.saveState()
}

// Never escalate solely on the strength of a record in the repository.
func (p Plan) allowsCleanup(path string, prev record) bool {
	physical := filepath.Join(prev.Parent, filepath.Base(path))
	for _, dep := range p.conf.Deploy {
		if !dep.Become {
			continue
		}
		target, err := p.expandPath(dep.Target)
		if err != nil {
			continue
		}
		target, err = filepath.Abs(target)
		if err != nil {
			continue
		}
		if path == target && physical == resolvedName(target) {
			return true
		}
		if dep.Action == "symlink-dir" || !strings.HasPrefix(path, strings.TrimSuffix(target, "/")+"/") {
			continue
		}
		base, err := filepath.EvalSymlinks(target)
		if err == nil && strings.HasPrefix(physical, strings.TrimSuffix(base, "/")+"/") {
			return true
		}
	}
	return false
}
