package engine

import (
	"fmt"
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
	if key == strings.ToLower(key) {
		key = strings.ToUpper(key)
	}
	v, ok := p.builtins[key]
	return v, ok
}

func (p *Plan) setVars(vars map[string]string) error {
	for k := range vars {
		if _, ok := p.builtin(k); ok || strings.HasPrefix(k, "env.") {
			return fmt.Errorf("variable %q is reserved", k)
		}
	}
	p.vars = vars
	return nil
}

func (p Plan) lookup(key string) (string, bool) {
	if name, ok := strings.CutPrefix(key, "env."); ok {
		v, ok := p.env[name]
		return v, ok
	}
	if v, ok := p.builtin(key); ok {
		return v, true
	}
	v, ok := p.vars[key]
	return v, ok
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
		if v, ok := p.lookup(key); ok {
			return v
		}
		err = fmt.Errorf("unresolved variable %q", key)
		return ""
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
		home := p.env["HOME"]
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
