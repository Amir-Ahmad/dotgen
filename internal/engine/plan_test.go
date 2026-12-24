package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
}

func fixture(t *testing.T) Plan {
	t.Helper()
	p, err := NewPlan(config.Config{Deploy: []config.Deploy{{Source: "home", Target: "~"}}}, t.TempDir(), map[string]string{"context": "work"}, map[string]string{"HOME": t.TempDir()})
	require.NoError(t, err)
	p.builtins = map[string]string{"OS": "linux", "ARCH": "amd64", "HOSTNAME": "amirpc"}
	return p
}

func compute(t *testing.T, p Plan) []Operation {
	t.Helper()
	ops, err := p.Compute()
	require.NoError(t, err)
	return ops
}

func TestParentDirectories(t *testing.T) {
	p := fixture(t)
	for _, name := range []string{"home/ssh/config", "home/ssh/key", "extra/ssh/more"} {
		writeFile(t, filepath.Join(p.baseDir, name), "")
	}
	p.conf.Deploy[0].Target = "~/a"
	p.conf.Deploy = append(p.conf.Deploy, config.Deploy{Source: "extra", Target: "~/a"})
	ops := compute(t, p)
	dir := filepath.Join(p.env["HOME"], "a")
	require.Len(t, ops, 5)
	require.Equal(t, Operation{Action: ActionMkdir, Target: dir, Status: StatusCreate}, ops[0])
	require.Equal(t, Operation{Action: ActionMkdir, Target: filepath.Join(dir, "ssh"), Status: StatusCreate}, ops[1])
	require.NoDirExists(t, dir)
}

func TestVariantPreferenceAndFallback(t *testing.T) {
	p := fixture(t)
	p.conf.Variants = &config.Variants{Delimiter: "#", Prefer: []string{"${HOSTNAME}", "${context}.${OS}", "${context}", "${OS}"}}
	dep := &p.conf.Deploy[0]
	dep.DotPrefix = true
	dep.Exclude = []string{"**/*.md", "${OS}"}
	for _, file := range []string{"functions", "functions.os#linux", "functions.os#darwin", "functions.local#amirpc", "functions.local#work", "functions.local#work.linux", "functions.local", "other#macbook", "fallback", "fallback#home", "ssh/config#work.linux", "ssh/config#linux", "ssh/config#work", "ssh/notes.md", "README.md", "linux/blah"} {
		writeFile(t, filepath.Join(p.baseDir, "home", file), "")
	}
	home := p.env["HOME"]
	link := func(src, target string) Operation {
		return Operation{Action: ActionSymlink, Status: StatusCreate, Source: filepath.Join(p.baseDir, "home", src), Target: filepath.Join(home, target)}
	}
	want := []Operation{link("fallback", ".fallback"), link("functions", ".functions"), link("functions.local#amirpc", ".functions.local"), link("functions.os#linux", ".functions.os"), {Action: ActionMkdir, Target: filepath.Join(home, ".ssh"), Status: StatusCreate}, link("ssh/config#work.linux", ".ssh/config")}
	require.Equal(t, want, compute(t, p))
	require.Equal(t, want, compute(t, p))
	p.builtins["OS"] = "darwin"
	p.builtins["HOSTNAME"] = "other"
	dep.Exclude = []string{"**/*.md", "linux"}
	want[2] = link("functions.local#work", ".functions.local")
	want[3] = link("functions.os#darwin", ".functions.os")
	want[5] = link("ssh/config#work", ".ssh/config")
	require.Equal(t, want, compute(t, p))
}

func TestDeployVariableConditions(t *testing.T) {
	p := fixture(t)
	writeFile(t, filepath.Join(p.baseDir, "home/test"), "")
	p.conf.Deploy[0].When = config.When{"OS": "linux", "ARCH": "amd64", "HOSTNAME": "amirpc", "context": "home", "region": "west"}
	p.vars["region"] = "west"
	require.Empty(t, compute(t, p))
	delete(p.vars, "context")
	require.Empty(t, compute(t, p))
	p.vars["context"] = "home"
	require.Len(t, compute(t, p), 1)
	p.vars["region"] = "east"
	require.Empty(t, compute(t, p))
	p.vars["region"] = "west"
	p.builtins["OS"] = "darwin"
	require.Empty(t, compute(t, p))
}

func TestDeployConditionsAndMissingSources(t *testing.T) {
	p := fixture(t)
	dep := &p.conf.Deploy[0]
	dep.When = config.When{"OS": "linux", "env.ON": "1"}
	require.Empty(t, compute(t, p))
	p.env["ON"] = ""
	require.Empty(t, compute(t, p))
	p.env["ON"] = "0"
	require.Empty(t, compute(t, p))
	p.env["ON"] = "1"
	dep.When["OS"] = "darwin"
	require.Empty(t, compute(t, p))
	dep.When["OS"] = "linux"
	_, err := p.Compute()
	require.ErrorIs(t, err, os.ErrNotExist)
	dep.Source = "bin/${OS}"
	require.Empty(t, compute(t, p))
	writeFile(t, filepath.Join(p.baseDir, "bin/linux/test"), "")
	dep.Target = "${env.HOME}/${context}"
	ops := compute(t, p)
	require.Len(t, ops, 2)
	require.Equal(t, filepath.Join(p.env["HOME"], "work/test"), ops[1].Target)
	dep.Source = "${unknown}"
	_, err = p.Compute()
	require.ErrorContains(t, err, "unresolved")
}

func TestDirectoryLink(t *testing.T) {
	p := fixture(t)
	src := filepath.Join(p.baseDir, "home")
	writeFile(t, filepath.Join(src, "a/b"), "")
	dep := &p.conf.Deploy[0]
	dep.Action = config.DeployActionSymlinkDir
	dep.Target = "~/dot"
	dest := filepath.Join(p.env["HOME"], "dot")
	require.Equal(t, []Operation{{Action: ActionSymlink, Target: dest, Source: src, Status: StatusCreate}}, compute(t, p))
	require.NoError(t, os.Symlink(src, dest))
	require.Equal(t, StatusUnchanged, compute(t, p)[0].Status)
	dep.Exclude = []string{"**"}
	_, err := p.Compute()
	require.ErrorContains(t, err, "exclude")
}

func TestInvalidPlan(t *testing.T) {
	for name, change := range map[string]func(*config.Config){
		"duplicate target": func(c *config.Config) { c.Deploy = append(c.Deploy, c.Deploy[0]) },
		"also required":    func(c *config.Config) { c.Deploy = append(c.Deploy, config.Deploy{Source: "home", Target: "~/a"}) },
		"unsupported":      func(c *config.Config) { c.Deploy[0].Action = "move" },
		"invalid glob":     func(c *config.Config) { c.Deploy[0].Exclude = []string{"["} },
		"delimiter":        func(c *config.Config) { c.Variants = &config.Variants{Prefer: []string{"${OS}"}} },
		"unresolved": func(c *config.Config) {
			c.Variants = &config.Variants{Delimiter: "#", Prefer: []string{"${missing}"}}
		},
		"after trimming": func(c *config.Config) { c.Templates = []config.Template{{Match: "a", TrimSuffix: "a"}} },
	} {
		t.Run(name, func(t *testing.T) {
			p := fixture(t)
			writeFile(t, filepath.Join(p.baseDir, "home/a"), "")
			change(&p.conf)
			_, err := p.Compute()
			require.ErrorContains(t, err, name)
		})
	}
}
