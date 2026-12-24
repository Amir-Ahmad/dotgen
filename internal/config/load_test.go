package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, contents string) string {
	t.Helper()

	d := t.TempDir()
	p := filepath.Join(d, "config.yaml")
	err := os.WriteFile(p, []byte(contents), 0644)
	if err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	return p
}

func TestLoadVars(t *testing.T) {
	vars, err := LoadVars(writeConfig(t, "vars:\n  context: work\n  count: '42'\n"))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"context": "work", "count": "42"}, vars)
	for _, bad := range []string{"context: work", "vars: {x: 42}", "vars: {x: true}", "vars: {x: null}", "vars: {x: [a]}", "vars: {x: {a: b}}"} {
		_, err := LoadVars(writeConfig(t, bad))
		require.Error(t, err, bad)
	}
}

func TestLoad(t *testing.T) {
	tests := map[string]struct {
		contents    string
		want        Config
		errContains string
	}{
		"unsupported version": {
			contents: `
version: 2

`,
			errContains: "unsupported config version: 2",
		},
		"no version": {
			contents: `
VERSION: 1

`,
			errContains: "error reading version from config file",
		},
		"empty config": {
			contents: `
version: 1

`,
			want: Config{
				Version: 1,
			},
		},
		"config with a deploy": {
			contents: `
version: 1

deploy:
  - source: home
    target: "~"
    exclude:
      - "**/*.md"
    when: {OS: linux, context: home, env.REGION: west}
`,
			want: Config{
				Version: 1,
				Deploy: []Deploy{
					{
						Source:  "home",
						Target:  "~",
						Exclude: []string{"**/*.md"},
						When:    When{"OS": "linux", "context": "home", "env.REGION": "west"},
					},
				},
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, tt.contents)
			got, err := Load(path)
			if tt.errContains != "" {
				require.ErrorContains(t, err, tt.errContains)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
