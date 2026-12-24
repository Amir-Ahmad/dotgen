package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

// Exercise the same pipe protocol without needing sudo in the test suite.
func TestBecomeHelper(t *testing.T) {
	if os.Getenv("DOTGEN_TEST_HELPER") != "1" {
		return
	}
	if err := ServeBecome(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestBecome(t *testing.T) {
	p := stateFixture(t)
	writeFile(t, filepath.Join(p.baseDir, "home/profile"), "user")
	writeFile(t, filepath.Join(p.baseDir, "etc/service"), "system")
	p.conf.Deploy = append(p.conf.Deploy, config.Deploy{
		Source: "etc", Target: "~/system", Action: config.DeployActionCopy, Become: true,
	})
	profile := filepath.Join(p.env["HOME"], "profile")
	service := filepath.Join(p.env["HOME"], "system/service")
	denied := &rootSession{command: func() (*exec.Cmd, error) {
		return exec.Command(os.Args[0], "-test.run=^TestBecomeHelper$"), nil
	}}
	defer denied.close()
	_, err := p.apply(denied)
	require.ErrorContains(t, err, "no changes applied")
	require.NoFileExists(t, profile)
	require.NoFileExists(t, service)

	starts := 0
	command := func() (*exec.Cmd, error) {
		starts++
		cmd := exec.Command(os.Args[0], "-test.run=^TestBecomeHelper$")
		cmd.Env = append(os.Environ(), "DOTGEN_TEST_HELPER=1")
		return cmd, nil
	}
	for range 2 {
		root := &rootSession{command: command}
		_, err = p.apply(root)
		root.close()
		require.NoError(t, err)
		require.Equal(t, 1, starts, "one helper for mkdir + copy, none for unchanged files")
		require.FileExists(t, profile)
		data, err := os.ReadFile(service)
		require.NoError(t, err)
		require.Equal(t, "system", string(data))
	}
	require.NoError(t, os.Remove(filepath.Join(p.baseDir, "etc/service")))
	root := &rootSession{command: command}
	_, err = p.apply(root)
	root.close()
	require.NoError(t, err)
	require.Equal(t, 2, starts, "one helper for file and directory cleanup")
	require.NoDirExists(t, filepath.Dir(service))
	require.FileExists(t, profile)
}

func TestBecomeSharedParent(t *testing.T) {
	p := fixture(t)
	p.conf.Deploy[0].Target = "~/shared/system"
	p.conf.Deploy[0].Become = true
	p.conf.Deploy = append(p.conf.Deploy, config.Deploy{Source: "user", Target: "~/shared"})
	writeFile(t, filepath.Join(p.baseDir, "home/service"), "")
	writeFile(t, filepath.Join(p.baseDir, "user/profile"), "")
	ops := compute(t, p)
	require.Equal(t, filepath.Join(p.env["HOME"], "shared"), ops[0].Target)
	require.False(t, ops[0].Become)
	require.True(t, ops[1].Become)
}
