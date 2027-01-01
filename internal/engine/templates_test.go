package engine

import (
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func TestTemplates(t *testing.T) {
	p := fixture(t)
	p.conf.Variants = &config.Variants{Delimiter: "#", Prefer: []string{"${OS}"}}
	p.conf.Deploy[0].Action = config.DeployActionCopy
	p.conf.Templates = []config.Template{
		{Match: "**/*.tmpl", TrimSuffix: ".tmpl", Exclude: []string{"**/*.op.tmpl", "raw.tmpl"}},
		{Match: "**/*.op.tmpl", TrimSuffix: ".op.tmpl", Command: []string{"sh", "-c", `tr a-z A-Z; printf %s "$ENABLE_OP"`}, When: config.When{"env.ENABLE_OP": "on"}},
	}
	p.env["FOO"] = "bar"
	writeFile(t, filepath.Join(p.baseDir, "home/secrets.op.tmpl"), "{{ not go }}")
	writeFile(t, filepath.Join(p.baseDir, "home/raw.tmpl"), "{{")
	writeFile(t, filepath.Join(p.baseDir, "home/a/b.tmpl"), "{{")
	writeFile(t, filepath.Join(p.baseDir, "home/a/b.tmpl#linux"), `{{.OS}} {{.Arch}} {{.Hostname}} {{.Vars.context}} {{env "FOO"}}`)
	home := p.env["HOME"]
	writeFile(t, filepath.Join(home, "a/b"), "linux amd64 amirpc work bar")
	writeFile(t, filepath.Join(home, "secrets"), "{{ NOT GO }}on")
	ops := compute(t, p)
	require.Len(t, ops, 2)
	require.Equal(t, ActionTemplate, ops[0].Action)
	require.Equal(t, StatusUnchanged, ops[0].Status)
	require.Equal(t, ActionCopy, ops[1].Action)
	require.Equal(t, StatusCreate, ops[1].Status)
	p.env["ENABLE_OP"] = "on"
	ops = compute(t, p)
	require.Len(t, ops, 3)
	require.Equal(t, ActionTemplate, ops[2].Action)
	require.Equal(t, StatusUnchanged, ops[2].Status)
	p.env["ENABLE_OP"] = "yes"
	require.Len(t, compute(t, p), 2)
	p.conf.Templates[1].When["env.ENABLE_OP"] = "yes"
	require.Equal(t, StatusConflict, compute(t, p)[2].Status)
}

func TestTemplateVariableCase(t *testing.T) {
	p := fixture(t)
	require.NoError(t, p.setVars(map[string]string{"Context": "Work"}))
	p.env["Setting"] = "Enabled"
	source := filepath.Join(p.baseDir, "file.tmpl")
	writeFile(t, source, `{{var "oS"}} {{var "CONTEXT"}} {{var "Env.setting"}} {{env "SETTING"}} {{.Vars.Context}}`)
	got, err := p.render(source, nil)
	require.NoError(t, err)
	require.Equal(t, "linux Work Enabled Enabled Work", string(got))
}

func TestTemplateErrors(t *testing.T) {
	p := fixture(t)
	source := filepath.Join(p.baseDir, "home/file.tmpl")
	p.conf.Templates = []config.Template{{Match: "**/*.tmpl", TrimSuffix: ".tmpl"}}
	for _, text := range []string{"{{", `{{.Vars.nope}}`, `{{var "nope"}}`, `{{env "MISSING"}}`} {
		writeFile(t, source, text)
		_, err := p.Compute()
		require.Error(t, err)
	}
	p.conf.Templates[0].Command = []string{"sh", "-c", "echo private; echo private >&2; exit 7"}
	_, err := p.Compute()
	require.ErrorContains(t, err, "exit status 7")
	require.NotContains(t, err.Error(), "private")
	writeFile(t, filepath.Join(p.baseDir, "home/file"), "")
	_, err = p.Compute()
	require.ErrorContains(t, err, "duplicate target")
}
