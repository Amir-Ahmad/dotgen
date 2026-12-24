package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

func (r record) matches(path string, st fs.FileInfo) (bool, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || parent != r.Parent {
		return false, err
	}
	switch r.Action {
	case ActionMkdir:
		return st.IsDir(), nil
	case ActionSymlink:
		if st.Mode()&fs.ModeSymlink == 0 {
			return false, nil
		}
		link, err := os.Readlink(path)
		if err != nil {
			return false, err
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(path), link)
		}
		return filepath.Clean(link) == r.Source, nil
	case ActionCopy, ActionTemplate:
		if !st.Mode().IsRegular() {
			return false, nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		return digest(data) == r.SHA256, nil
	}
	return false, nil
}

// Resolve only the parent: two names for the same link are aliases, but the
// link and its referent are distinct deployment targets.
func resolvedName(path string) string {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return path
	}
	return filepath.Join(parent, filepath.Base(path))
}

const statusMissing Status = "missing"

// Visit children first, so plan can predict which directories will be empty.
func (p Plan) cleanup(ops []Operation, root *rootSession) ([]Operation, error) {
	if len(p.state.Targets) == 0 {
		return ops, nil
	}
	desired := map[string]bool{}
	parents := map[string]bool{}
	protected := map[string]bool{resolvedName(p.statePath): true}
	for _, op := range ops {
		desired[op.Target] = true
		protected[resolvedName(op.Target)] = true
		if op.Source != "" {
			protected[resolvedName(op.Source)] = true
		}
		for d := filepath.Dir(op.Target); !parents[d]; d = filepath.Dir(d) {
			parents[d] = true
		}
	}
	paths := slices.Sorted(maps.Keys(p.state.Targets))
	slices.Reverse(paths)
	removing := map[string]map[string]bool{}
	for _, path := range paths {
		prev := p.state.Targets[path]
		if desired[path] || (parents[path] && prev.Action == ActionMkdir) {
			continue
		}
		op := Operation{Target: path, Action: prev.Action, Become: prev.Become, Stale: true, Status: StatusConflict}
		if parents[path] || protected[filepath.Join(prev.Parent, filepath.Base(path))] {
			ops = append(ops, op)
			continue
		}
		if op.Become && !p.allowsCleanup(path, prev) {
			op.Become = false
		}
		reply, err := root.run(rootRequest{Op: op, Previous: prev, Removing: removing[path]})
		if err != nil {
			if !errors.Is(err, fs.ErrPermission) {
				return nil, err
			}
			ops = append(ops, op)
			continue
		}
		op.Status = reply.Status
		switch op.Status {
		case statusMissing:
			delete(p.state.Targets, path)
			p.state.dirty = true
			continue
		case StatusUnchanged: // non-empty directory
			continue
		case StatusRemove:
			parent := filepath.Dir(path)
			if removing[parent] == nil {
				removing[parent] = map[string]bool{}
			}
			removing[parent][filepath.Base(path)] = true
		}
		ops = append(ops, op)
	}
	return ops, nil
}

// Recheck the recorded fingerprint at removal time, including in the helper.
func (req rootRequest) cleanup() (Status, error) {
	path := req.Op.Target
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return statusMissing, nil
	}
	if err != nil {
		return "", err
	}
	ok, err := req.Previous.matches(path, st)
	if err != nil {
		return "", err
	}
	if !ok {
		if req.Install {
			return "", fmt.Errorf("stale target changed since inspection")
		}
		return StatusConflict, nil
	}
	if req.Install {
		if st.IsDir() {
			err = syscall.Rmdir(path)
		} else {
			err = syscall.Unlink(path)
		}
		return StatusRemove, err
	}
	if st.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if !req.Removing[e.Name()] {
				return StatusUnchanged, nil
			}
		}
	}
	// A removed become rule cannot authorize a helper call. Report a
	// conflict before applying other changes if ordinary unlink would fail.
	if req.Previous.Become && !req.Op.Become && syscall.Access(filepath.Dir(path), 3) != nil {
		return StatusConflict, nil
	}
	return StatusRemove, nil
}
