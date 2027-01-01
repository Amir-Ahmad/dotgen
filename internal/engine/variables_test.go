package engine

import (
	"testing"

	"github.com/amir-ahmad/dotgen/internal/config"
	"github.com/stretchr/testify/require"
)

func TestBuiltins(t *testing.T) {
	require.Equal(t, "wsl", operatingSystem("linux", "4.4.0-Microsoft"))
	require.Equal(t, "wsl", operatingSystem("linux", "5.15.0-microsoft-standard-WSL2"))
	require.Equal(t, "linux", operatingSystem("linux", "6.1"))
	require.Equal(t, "darwin", operatingSystem("darwin", ""))
	for _, k := range []string{"OS", "ARCH", "HOSTNAME", "os", "arch", "hostname", "env.HOME", "Os", "HostName", "EnV.home"} {
		_, err := NewPlan(config.Config{}, t.TempDir(), map[string]string{k: "bad"}, nil)
		require.ErrorContains(t, err, "reserved")
	}
}

func TestEnvironmentVars(t *testing.T) {
	vars := map[string]string{"context": "home", "suffix": "old", "keep": "file"}
	p, err := NewPlan(config.Config{}, t.TempDir(), vars, map[string]string{
		"DOTGEN_VAR_CONTEXT": "work", "DOTGEN_VAR_suffix": "",
		"DOTGEN_VAR_X": "a=b", "DOTGEN_VAR_": "ignored", "OTHER": "ignored",
	})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"context": "work", "suffix": "", "keep": "file", "x": "a=b"}, p.vars)
	require.Equal(t, "home", vars["context"])

	_, err = NewPlan(config.Config{}, t.TempDir(), nil, map[string]string{"DOTGEN_VAR_OS": "bad"})
	require.ErrorContains(t, err, "reserved")
}

func TestBuiltinAliases(t *testing.T) {
	p := fixture(t)
	got, err := p.interpolateString("${os}/${arch}/${hostname}")
	require.NoError(t, err)
	require.Equal(t, "linux/amd64/amirpc", got)
	require.True(t, p.enabled(config.When{"os": "linux", "arch": "amd64", "hostname": "amirpc"}))
	require.True(t, p.enabled(config.When{"Os": "linux", "CONTEXT": "work", "EnV.home": p.env["HOME"]}))
	require.False(t, p.enabled(config.When{"Context": "Work"}))
}

func TestVariableCaseCollisions(t *testing.T) {
	p := fixture(t)
	require.ErrorContains(t, p.setVars(map[string]string{"Foo": "a", "foo": "b"}), "duplicate variable")
	p.env["Foo"], p.env["foo"] = "a", "b"
	got, err := p.interpolateString("${ENV.Foo}/${env.foo}")
	require.NoError(t, err)
	require.Equal(t, "a/b", got)
	_, err = p.interpolateString("${env.FOO}")
	require.Error(t, err)
}

func TestInterpolateString(t *testing.T) {
	tests := map[string]struct {
		builtins map[string]string
		env      map[string]string
		vars     map[string]string
		str      string
		want     string
		wantErr  bool
	}{
		"os": {
			builtins: map[string]string{
				"OS": "linux",
			},
			str:  "${OS}",
			want: "linux",
		},
		"os with path": {
			builtins: map[string]string{
				"OS": "linux",
			},
			str:  "~/.dotfiles/${OS}",
			want: "~/.dotfiles/linux",
		},
		"unterminated":  {str: "${OS", wantErr: true},
		"empty name":    {str: "${}", wantErr: true},
		"literal value": {str: "${foo}", vars: map[string]string{"foo": "${OS}"}, want: "${OS}"},
		"empty string": {
			str:  "",
			want: "",
		},
		"no variables": {
			str:  "~/.dotfiles/common",
			want: "~/.dotfiles/common",
		},
		"braces without dollar are literal": {
			builtins: map[string]string{"OS": "linux"},
			str:      "~/.dotfiles/{OS}",
			want:     "~/.dotfiles/{OS}",
		},
		"builtin without braces": {
			builtins: map[string]string{"OS": "linux"},
			str:      "$OS",
			want:     "linux",
		},
		"multiple builtins": {
			builtins: map[string]string{"OS": "linux", "ARCH": "amd64"},
			str:      "bin/${OS}-${ARCH}",
			want:     "bin/linux-amd64",
		},
		"same variable repeated": {
			builtins: map[string]string{"OS": "linux"},
			str:      "${OS}/${OS}",
			want:     "linux/linux",
		},
		"var": {
			vars: map[string]string{"profile": "work"},
			str:  "profiles/${profile}",
			want: "profiles/work",
		},
		"env": {
			env:  map[string]string{"HOME": "/home/amir"},
			str:  "${env.HOME}/.config",
			want: "/home/amir/.config",
		},
		"env does not fall back to vars": {
			vars:    map[string]string{"HOME": "/home/amir"},
			str:     "${env.HOME}",
			wantErr: true,
		},
		"env, var and builtin combined": {
			builtins: map[string]string{"OS": "linux"},
			vars:     map[string]string{"profile": "work"},
			env:      map[string]string{"HOME": "/home/amir"},
			str:      "${env.HOME}/${profile}/${OS}",
			want:     "/home/amir/work/linux",
		},
		"empty value": {
			vars: map[string]string{"suffix": ""},
			str:  "foo${suffix}",
			want: "foo",
		},
		"unresolved var": {
			builtins: map[string]string{"OS": "linux"},
			str:      "${nope}",
			wantErr:  true,
		},
		"unresolved var without braces": {
			str:     "$nope",
			wantErr: true,
		},
		"unresolved env": {
			env:     map[string]string{"HOME": "/home/amir"},
			str:     "${env.NOPE}",
			wantErr: true,
		},
		"one unresolved among resolved": {
			builtins: map[string]string{"OS": "linux"},
			str:      "${OS}/${nope}",
			wantErr:  true,
		},
		"var names are case insensitive": {
			vars: map[string]string{"ProFile": "Work"},
			str:  "${PROFILE}/$profile",
			want: "Work/Work",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			p := Plan{
				builtins: tt.builtins,
				env:      tt.env,
			}
			require.NoError(t, p.setVars(tt.vars))

			got, err := p.interpolateString(tt.str)
			gotErr := err != nil
			if tt.wantErr != gotErr {
				t.Errorf("errcheck: expected %t, got: %t", tt.wantErr, gotErr)
				return
			}

			if tt.want != got {
				t.Errorf("expected: %s, got: %s", tt.want, got)
			}
		})
	}
}
