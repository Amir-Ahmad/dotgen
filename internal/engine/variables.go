package engine

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/amir-ahmad/dotgen/internal/config"
)

// LoadPlan resolves .dotgen/config.yaml relative to the caller, but sources
// relative to the repository and varsFile relative to the config directory.
func LoadPlan(path string) (Plan, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Plan{}, err
	}
	conf, err := config.Load(path)
	if err != nil {
		return Plan{}, err
	}
	env := map[string]string{}
	for _, pair := range os.Environ() {
		k, v, _ := strings.Cut(pair, "=")
		env[k] = v
	}
	p, err := NewPlan(conf, filepath.Dir(filepath.Dir(path)), nil, env)
	if err != nil {
		return Plan{}, err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".state.json"
	if filepath.Base(path) == "config.yaml" {
		name = "state.json"
	}
	p.statePath = filepath.Join(filepath.Dir(path), name)
	if p.statePath == path {
		return Plan{}, fmt.Errorf("config and state paths overlap")
	}
	if conf.VarsFile != "" {
		name, err := p.expandPath(conf.VarsFile)
		if err != nil {
			return Plan{}, err
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(path), name)
		}
		vars, err := config.LoadVars(name)
		if err != nil {
			return Plan{}, err
		}
		if err := p.setVars(vars); err != nil {
			return Plan{}, err
		}
	}
	return p, nil
}

func operatingSystem(goos, release string) string {
	if goos == "linux" && strings.Contains(strings.ToLower(release), "microsoft") {
		return "wsl"
	}
	return goos
}

func NewPlan(conf config.Config, baseDir string, vars, env map[string]string) (Plan, error) {
	if baseDir == "" {
		return Plan{}, fmt.Errorf("baseDir must be set")
	}
	baseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return Plan{}, err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return Plan{}, err
	}
	release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	p := Plan{
		conf: conf, baseDir: baseDir, env: env,
		builtins: map[string]string{
			"OS":       operatingSystem(runtime.GOOS, string(release)),
			"ARCH":     runtime.GOARCH,
			"HOSTNAME": hostname,
		},
	}
	if err := p.setVars(vars); err != nil {
		return Plan{}, err
	}
	return p, nil
}

func (p Plan) builtin(key string) (string, bool) {
	v, ok := p.builtins[strings.ToUpper(key)]
	return v, ok
}

func (p *Plan) setVars(vars map[string]string) error {
	merged, err := p.normalizeVars(vars, "")
	if err != nil {
		return err
	}
	overrides, err := p.normalizeVars(p.env, "DOTGEN_VAR_")
	if err != nil {
		return err
	}
	maps.Copy(merged, overrides)
	p.vars = merged
	return nil
}

func (p Plan) normalizeVars(source map[string]string, prefix string) (map[string]string, error) {
	vars := make(map[string]string)
	for k, value := range source {
		name, ok := strings.CutPrefix(k, prefix)
		if !ok || name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := p.builtin(key); ok || strings.HasPrefix(key, "env.") {
			return nil, fmt.Errorf("variable %q is reserved", name)
		}
		if _, ok := vars[key]; ok {
			return nil, fmt.Errorf("duplicate variable %q (names are case-insensitive)", key)
		}
		vars[key] = value
	}
	return vars, nil
}

// Preserve original names for templates and commands. If the environment
// contains multiple spellings, only an exact match can disambiguate them.
func lookupFold(values map[string]string, name string) (string, bool) {
	if v, ok := values[name]; ok {
		return v, true
	}
	var value string
	var found bool
	for k, v := range values {
		if strings.EqualFold(k, name) {
			if found {
				return "", false
			}
			value, found = v, true
		}
	}
	return value, found
}

func (p Plan) lookup(key string) (string, bool) {
	if prefix, name, ok := strings.Cut(key, "."); ok && strings.EqualFold(prefix, "env") {
		return lookupFold(p.env, name)
	}
	if v, ok := p.builtin(key); ok {
		return v, true
	}
	v, ok := p.vars[strings.ToLower(key)]
	return v, ok
}

func (p Plan) resolve(key string) (string, error) {
	if v, ok := p.lookup(key); ok {
		return v, nil
	}
	return "", fmt.Errorf("unresolved variable %q", key)
}

func (p Plan) interpolateString(s string) (string, error) {
	// os.Expand silently drops malformed references, which could change a path.
	for rest := s; ; {
		_, tail, found := strings.Cut(rest, "${")
		if !found {
			break
		}
		name, next, closed := strings.Cut(tail, "}")
		if !closed || name == "" || strings.Contains(name, "${") {
			return "", fmt.Errorf("malformed variable reference")
		}
		rest = next
	}
	var err error
	out := os.Expand(s, func(key string) string {
		if err != nil {
			return ""
		}
		var value string
		value, err = p.resolve(key)
		return value
	})
	if err != nil {
		return "", err
	}
	return out, nil
}

func (p Plan) expandPath(s string) (string, error) {
	path, err := p.interpolateString(s)
	if err != nil {
		return "", err
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, _ := lookupFold(p.env, "HOME")
		if !filepath.IsAbs(home) {
			return "", fmt.Errorf("HOME must be an absolute path")
		}
		path = filepath.Join(home, path[1:])
	}
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	return filepath.Clean(path), nil
}

func (p Plan) enabled(w config.When) bool {
	for key, want := range w {
		if got, ok := p.lookup(key); !ok || got != want {
			return false
		}
	}
	return true
}
