package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func TestApplyPrivateModes(t *testing.T) {
	p := fixture(t)
	p.conf.Deploy[0].Action = config.DeployActionCopy
	for name, mode := range map[string]os.FileMode{"bin/tool": 0755, "config": 0644} {
		src := filepath.Join(p.baseDir, "home", name)
		writeFile(t, src, "data")
		require.NoError(t, os.Chmod(src, mode))
	}
	_, err := p.Apply()
	require.NoError(t, err)
	for name, want := range map[string]os.FileMode{"bin": 0700, "bin/tool": 0700, "config": 0600} {
		info, err := os.Stat(filepath.Join(p.env["HOME"], name))
		require.NoError(t, err)
		require.Equal(t, want, info.Mode().Perm(), name)
	}
}

func TestApplyForceProtectsSource(t *testing.T) {
	p := fixture(t)
	p.Force = true
	source := filepath.Join(p.baseDir, "home")
	writeFile(t, filepath.Join(source, "file"), "original")
	p.conf.Deploy[0].Target = "~/alias"
	require.NoError(t, os.Symlink(source, filepath.Join(p.env["HOME"], "alias")))
	_, err := p.Apply()
	require.ErrorIs(t, err, ErrConflicts)
	data, err := os.ReadFile(filepath.Join(source, "file"))
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
}

func TestInstallDoesNotClobberLateArrival(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "file")
	writeFile(t, target, "local")
	err := install(Operation{Action: ActionCopy, Status: StatusCreate, Target: target}, fileOutput{[]byte("new"), 0600})
	require.ErrorIs(t, err, os.ErrExist)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "local", string(data))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
