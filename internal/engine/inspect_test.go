package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func TestDestinationStatus(t *testing.T) {
	for _, tc := range []struct {
		kind       string
		link, copy Status
	}{
		{"missing", StatusCreate, StatusCreate},
		{"same", StatusConflict, StatusUnchanged},
		{"different", StatusConflict, StatusConflict},
		{"directory", StatusConflict, StatusConflict},
		{"absolute link", StatusUnchanged, StatusConflict},
		{"relative link", StatusUnchanged, StatusConflict},
		{"dangling link", StatusConflict, StatusConflict},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			p := fixture(t)
			src := filepath.Join(p.baseDir, "home/file")
			writeFile(t, src, "source")
			dest := filepath.Join(p.env["HOME"], "file")
			switch tc.kind {
			case "same":
				writeFile(t, dest, "source")
			case "different":
				writeFile(t, dest, "local")
			case "directory":
				require.NoError(t, os.Mkdir(dest, 0700))
			case "absolute link":
				require.NoError(t, os.Symlink(src, dest))
			case "relative link":
				rel, err := filepath.Rel(filepath.Dir(dest), src)
				require.NoError(t, err)
				require.NoError(t, os.Symlink(rel, dest))
			case "dangling link":
				require.NoError(t, os.Symlink("missing", dest))
			}
			require.Equal(t, tc.link, compute(t, p)[0].Status)
			p.conf.Deploy[0].Action = config.DeployActionCopy
			require.Equal(t, tc.copy, compute(t, p)[0].Status)
			p.Force = true
			want := tc.copy
			if tc.kind != "directory" && want == StatusConflict {
				want = StatusUpdate
			}
			require.Equal(t, want, compute(t, p)[0].Status)
		})
	}
}

func TestBlockedParent(t *testing.T) {
	p := fixture(t)
	for _, name := range []string{"dir/nested/a", "dir/nested/b", "dir/other/c", "ok"} {
		writeFile(t, filepath.Join(p.baseDir, "home", name), "")
	}
	writeFile(t, filepath.Join(p.env["HOME"], "dir"), "blocking")
	ops := compute(t, p)
	require.Len(t, ops, 4)
	for _, op := range ops[:3] {
		require.Equal(t, StatusConflict, op.Status)
	}
	require.Equal(t, StatusCreate, ops[3].Status)
}

func TestUnreadableDestination(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read mode 000 files")
	}
	p := fixture(t)
	p.conf.Deploy[0].Action = config.DeployActionCopy
	writeFile(t, filepath.Join(p.baseDir, "home/file"), "data")
	target := filepath.Join(p.env["HOME"], "file")
	writeFile(t, target, "data")
	require.NoError(t, os.Chmod(target, 0))
	_, err := p.Compute()
	require.ErrorIs(t, err, os.ErrPermission)
	require.ErrorContains(t, err, target)
}
