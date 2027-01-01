package engine

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/bmatcuk/doublestar/v4"
)

func (p Plan) templates() ([]config.Template, error) {
	var rules []config.Template
	for _, r := range p.conf.Templates {
		match, err := p.patterns([]string{r.Match})
		if err != nil {
			return nil, err
		}
		r.Match = match[0]
		r.Exclude, err = p.patterns(r.Exclude)
		if err != nil {
			return nil, err
		}
		r.TrimSuffix, err = p.interpolateString(r.TrimSuffix)
		if err != nil {
			return nil, err
		}
		if strings.Contains(r.TrimSuffix, "/") {
			return nil, fmt.Errorf("trimSuffix must not contain a slash")
		}
		if r.Command != nil && (len(r.Command) == 0 || r.Command[0] == "") {
			return nil, fmt.Errorf("empty template command")
		}
		rules = append(rules, r)
	}
	return rules, nil
}

func templateFor(rules []config.Template, path string) *config.Template {
	for i, r := range rules {
		if doublestar.MatchUnvalidated(r.Match, path) && !matches(r.Exclude, path) {
			return &rules[i]
		}
	}
	return nil
}

// Commands replace Go templating. Never send their output to the plan printer.
func (p Plan) render(source string, command []string) ([]byte, error) {
	raw, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	if len(command) > 0 {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Dir = p.baseDir
		cmd.Stdin = bytes.NewReader(raw)
		cmd.Env = []string{}
		for k, v := range p.env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("%s: command %q: %w", source, command[0], err)
		}
		return out, nil
	}
	funcs := template.FuncMap{
		"env": func(key string) (string, error) {
			v, ok := lookupFold(p.env, key)
			if !ok {
				return "", fmt.Errorf("missing environment variable %q", key)
			}
			return v, nil
		},
		"var": p.resolve,
	}
	t, err := template.New(filepath.Base(source)).Option("missingkey=error").Funcs(funcs).Parse(string(raw))
	if err != nil {
		return nil, err
	}
	data := struct {
		OS, Arch, Hostname string
		Vars               map[string]string
	}{p.builtins["OS"], p.builtins["ARCH"], p.builtins["HOSTNAME"], p.vars}
	var out bytes.Buffer
	if err := t.Execute(&out, data); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
