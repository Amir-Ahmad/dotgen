package engine

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type inspector struct {
	root     *rootSession
	userDirs map[string]bool
	dirs     map[string]Status
	ops      []Operation
}

func (p Plan) inspect(jobs []pending, outputs map[string]fileOutput, root *rootSession) ([]Operation, error) {
	in := inspector{root: root, dirs: make(map[string]Status), userDirs: make(map[string]bool)}
	// Shared parents must remain accessible to ordinary deployments, even
	// when a become job happens to discover them first.
	for _, job := range jobs {
		if !job.Become {
			for d := filepath.Dir(job.Target); !in.userDirs[d]; d = filepath.Dir(d) {
				in.userDirs[d] = true
			}
		}
	}
	for _, job := range jobs {
		var content []byte
		var err error
		switch job.Action {
		case ActionTemplate:
			content, err = p.render(job.Source, job.command)
		case ActionCopy:
			content, err = os.ReadFile(job.Source)
		}
		if err != nil {
			return nil, err
		}

		parent, err := in.ensureDir(filepath.Dir(job.Target))
		if err != nil {
			return nil, err
		}
		if parent == StatusConflict {
			job.Status = StatusConflict
		} else {
			reply, err := root.run(rootRequest{Op: job.Operation, Content: content, Force: p.Force, Previous: p.state.Targets[job.Target]})
			job.Status = reply.Status
			if err != nil {
				return nil, err
			}
		}
		// Only apply needs to retain the exact bytes we compared.
		if outputs != nil && job.Action != ActionSymlink && job.Status != StatusConflict {
			outputs[job.Target] = fileOutput{content, job.mode}
		}
		in.ops = append(in.ops, job.Operation)
	}
	return in.ops, nil
}

// ensureDir plans missing directories parent-first. A blocked ancestor makes
// every descendant a conflict without probing paths below the obstruction.
func (in *inspector) ensureDir(dir string) (Status, error) {
	if status, seen := in.dirs[dir]; seen {
		return status, nil
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return StatusUnchanged, nil
	}
	status, err := in.ensureDir(parent)
	if err != nil {
		return "", err
	}
	if status == StatusConflict {
		in.dirs[dir] = StatusConflict
		return StatusConflict, nil
	}

	mkdir := Operation{Action: ActionMkdir, Target: dir, Become: !in.userDirs[dir]}
	reply, err := in.root.run(rootRequest{Op: mkdir})
	mkdir.Status = reply.Status
	if err != nil {
		return "", err
	}
	in.dirs[dir] = mkdir.Status
	if mkdir.Status == StatusCreate {
		in.ops = append(in.ops, mkdir)
	}
	return mkdir.Status, nil
}

func inspectDestination(op Operation, content []byte, force bool, previous record) (Status, error) {
	st, err := os.Lstat(op.Target)
	if errors.Is(err, fs.ErrNotExist) {
		return StatusCreate, nil
	}
	if err != nil {
		return "", err
	}
	switch op.Action {
	case ActionMkdir:
		// Follow existing parent links, but not destination links.
		if st.Mode()&fs.ModeSymlink != 0 {
			st, err = os.Stat(op.Target)
			if errors.Is(err, fs.ErrNotExist) {
				return StatusConflict, nil
			}
			if err != nil {
				return "", err
			}
		}
		if st.IsDir() {
			return StatusUnchanged, nil
		}
	case ActionSymlink:
		if st.Mode()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(op.Target)
			if err != nil {
				return "", err
			}
			if !filepath.IsAbs(link) {
				link = filepath.Join(filepath.Dir(op.Target), link)
			}
			if filepath.Clean(link) == op.Source {
				return StatusUnchanged, nil
			}
		}
	default:
		if st.Mode().IsRegular() {
			actual, err := os.ReadFile(op.Target)
			if err != nil {
				return "", err
			}
			if bytes.Equal(actual, content) {
				return StatusUnchanged, nil
			}
		}
	}
	if !st.Mode().IsRegular() && st.Mode()&fs.ModeSymlink == 0 {
		return StatusConflict, nil
	}
	if !force {
		if previous.Action == "" || previous.Action == ActionMkdir {
			return StatusConflict, nil
		}
		matched, err := previous.matches(op.Target, st)
		if err != nil || !matched {
			return StatusConflict, err
		}
	}
	// A symlinked parent can make the target alias the source.
	src, err := os.Lstat(op.Source)
	if err != nil {
		return "", err
	}
	if os.SameFile(src, st) {
		return StatusConflict, nil
	}
	return StatusUpdate, nil
}
