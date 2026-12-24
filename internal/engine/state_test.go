package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func stateFixture(t *testing.T) Plan {
	t.Helper()
	p := fixture(t)
	p.statePath = filepath.Join(p.baseDir, "state.json")
	return p
}

func TestCleanupLinksAndDirectories(t *testing.T) {
	p := stateFixture(t)
	src := filepath.Join(p.baseDir, "home/sub/file")
	target := filepath.Join(p.env["HOME"], "sub/file")
	writeFile(t, src, "source")
	_, err := p.Apply()
	require.NoError(t, err)
	st, err := os.Stat(p.statePath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), st.Mode().Perm())
	require.NoError(t, os.Remove(src))
	local := filepath.Join(filepath.Dir(target), "local")
	writeFile(t, local, "local")
	ops := compute(t, p)
	require.Len(t, ops, 1)
	require.Equal(t, StatusRemove, ops[0].Status)
	require.NoError(t, os.Remove(target))
	require.NoError(t, os.Symlink(local, target))
	p.Force = true
	_, err = p.Apply()
	require.ErrorIs(t, err, ErrConflicts)
	require.FileExists(t, target)
	require.NoError(t, os.Remove(target))
	require.NoError(t, os.Symlink(src, target))
	_, err = p.Apply()
	require.NoError(t, err)
	_, err = os.Lstat(target)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.FileExists(t, local)
	require.NoError(t, os.Remove(local))
	_, err = p.Apply()
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Dir(target))
}

func TestCleanupRedirectedParent(t *testing.T) {
	p := stateFixture(t)
	p.conf.Deploy[0].Action = config.DeployActionCopy
	src := filepath.Join(p.baseDir, "home/alias/file")
	writeFile(t, src, "same")
	alias := filepath.Join(p.env["HOME"], "alias")
	require.NoError(t, os.Symlink(t.TempDir(), alias))
	_, err := p.Apply()
	require.NoError(t, err)
	require.NoError(t, os.Remove(alias))
	require.NoError(t, os.Symlink(t.TempDir(), alias))
	writeFile(t, filepath.Join(alias, "file"), "same")
	require.NoError(t, os.Remove(src))
	_, err = p.Apply()
	require.ErrorIs(t, err, ErrConflicts)
	require.FileExists(t, filepath.Join(alias, "file"))
}

func TestCustomStateAndCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.yaml")
	writeFile(t, path, "version: 1\n")
	p, err := LoadPlan(path)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(filepath.Dir(path), "work.state.json"), p.statePath)
	for _, data := range []string{"{", `{"version":2,"targets":{}}`, `{"version":1,"targets":{"../x":{}}}`, `{"version":1,"targets":{}} {}`} {
		writeFile(t, p.statePath, data)
		_, err = p.Compute()
		require.ErrorContains(t, err, "state")
		_, err = p.Apply()
		require.ErrorContains(t, err, "state")
		actual, err := os.ReadFile(p.statePath)
		require.NoError(t, err)
		require.Equal(t, data, string(actual))
	}
}

func TestCleanupRechecksFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	writeFile(t, path, "before")
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	require.NoError(t, err)
	req := rootRequest{Op: Operation{Target: path, Stale: true}, Previous: record{Action: ActionCopy, Parent: parent, SHA256: digest([]byte("before"))}}
	reply, err := req.execute()
	require.NoError(t, err)
	require.Equal(t, StatusRemove, reply.Status)
	writeFile(t, path, "after")
	req.Install = true
	_, err = req.execute()
	require.Error(t, err)
	require.FileExists(t, path)
}
