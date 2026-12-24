package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/amir-ahmad/dotgen/internal/config"
)

type Plan struct {
	// Force permits replacement of an existing regular file or symlink.
	Force               bool
	conf                config.Config
	baseDir             string
	statePath           string
	state               *deploymentState
	builtins, env, vars map[string]string
}

// A pending operation has not yet read or rendered file contents.
type pending struct {
	Operation
	command []string
	mode    os.FileMode
}

func (p Plan) Compute() ([]Operation, error) {
	root := newRootSession()
	defer root.close()
	if err := p.loadState(); err != nil {
		return nil, err
	}
	return p.compute(nil, root)
}

func (p Plan) compute(outputs map[string]fileOutput, root *rootSession) ([]Operation, error) {
	variants, err := p.variants()
	if err != nil {
		return nil, err
	}
	rules, err := p.templates()
	if err != nil {
		return nil, err
	}
	var jobs []pending
	for i, dep := range p.conf.Deploy {
		if !p.enabled(dep.When) {
			continue
		}
		batch, err := p.discover(dep, variants, rules)
		if err != nil {
			return nil, fmt.Errorf("deploy[%d]: %w", i, err)
		}
		jobs = append(jobs, batch...)
	}
	if err := checkTargets(jobs); err != nil {
		return nil, err
	}
	if p.statePath != "" {
		stateName := resolvedName(p.statePath)
		for _, job := range jobs {
			target, source := resolvedName(job.Target), resolvedName(job.Source)
			if target == stateName || source == stateName || strings.HasPrefix(job.Target, p.statePath+"/") {
				return nil, fmt.Errorf("deployment overlaps state file %s", p.statePath)
			}
			if target == source {
				return nil, fmt.Errorf("target aliases its source: %s", job.Target)
			}
		}
	}
	ops, err := p.inspect(jobs, outputs, root)
	if err != nil {
		return nil, err
	}
	return p.cleanup(ops, root)
}

func (p Plan) discover(dep config.Deploy, v variants, rules []config.Template) ([]pending, error) {
	action := ActionSymlink
	switch dep.Action {
	case "", config.DeployActionSymlink:
	case config.DeployActionCopy:
		action = ActionCopy
	case config.DeployActionSymlinkDir:
		if len(dep.Exclude) > 0 {
			return nil, fmt.Errorf("symlink-dir cannot use exclude")
		}
	default:
		return nil, fmt.Errorf("unsupported deploy action %q", dep.Action)
	}
	source, err := p.expandPath(dep.Source)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(source) {
		source = filepath.Join(p.baseDir, source)
	}
	target, err := p.expandPath(dep.Target)
	if err != nil {
		return nil, err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	exclude, err := p.patterns(dep.Exclude)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(source)
	if errors.Is(err, fs.ErrNotExist) && strings.Contains(dep.Source, "$") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("source %s must be a directory", source)
	}
	if dep.Action == config.DeployActionSymlinkDir {
		return []pending{{Operation: Operation{Source: source, Target: target, Action: ActionSymlink, Become: dep.Become}}}, nil
	}
	files, err := v.files(source, exclude)
	if err != nil {
		return nil, err
	}
	var jobs []pending
	for _, file := range files {
		rel := file.relative
		job := pending{Operation: Operation{Source: file.source, Action: action, Become: dep.Become}}
		if rule := templateFor(rules, rel); rule != nil {
			if !p.enabled(rule.When) {
				continue
			}
			name := strings.TrimSuffix(filepath.Base(rel), rule.TrimSuffix)
			if !validName(name) {
				return nil, fmt.Errorf("invalid name after trimming %q", rel)
			}
			rel = filepath.Join(filepath.Dir(rel), name)
			job.Action = ActionTemplate
			job.command = rule.Command
		}
		if dep.DotPrefix {
			rel = "." + rel
		}
		if job.Action != ActionSymlink {
			info, err := os.Stat(job.Source)
			if err != nil {
				return nil, err
			}
			job.mode = 0600 | (info.Mode() & 0100)
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("cannot read non-regular source %s", job.Source)
			}
		}
		job.Target = filepath.Join(target, rel)
		jobs = append(jobs, job)
	}
	return jobs, nil
}

// Reject ambiguous plans before running any external template commands.
func checkTargets(jobs []pending) error {
	seen := map[string]string{}
	for _, job := range jobs {
		if prev, ok := seen[job.Target]; ok {
			return fmt.Errorf("duplicate target %s from %s and %s", job.Target, prev, job.Source)
		}
		seen[job.Target] = job.Source
	}
	for _, job := range jobs {
		for dir := filepath.Dir(job.Target); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if _, ok := seen[dir]; ok {
				return fmt.Errorf("target %s also required as a directory", dir)
			}
		}
	}
	return nil
}
