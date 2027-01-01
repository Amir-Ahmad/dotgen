# dotgen

Dotgen is a yaml config based dotfile manager. 

```sh
dotgen plan    # a.k.a dry-run: see what changes dotgen will make.
dotgen apply   # apply
```

Both commands read `.dotgen/config.yaml` by default. Use `-c` for another path.

## Example

`.dotgen/config.yaml`:

```yaml
version: 1
varsFile: vars.yaml

variants:
  delimiter: "#"
  prefer: ["${HOSTNAME}", "${context}.${OS}", "${context}", "${OS}"]

templates:
  - match: "**/*.tmpl"
    trimSuffix: .tmpl

deploy:
  - source: config
    target: "~/.config"
  # symlink files in bin/linux or bin/darwin to ~/bin/.
  - source: "bin/${OS}"
    target: "~/bin"
  # on linux, copy files from etc/ with sudo.
  - source: etc
    target: /etc
    action: copy
    become: true
    when:
      OS: linux
      context: home
```

`.dotgen/vars.yaml`:

```yaml
vars:
  context: home
```

`varsFile` is optional, relative to the config directory, and accepts string values only. Use `${context}` for user variables, `${env.HOME}` for environment variables, or the built-ins `${OS}` (`linux`, `darwin`, `wsl`), `${ARCH}` and `${HOSTNAME}`.

Variable names are case-insensitive.

You can also define variables using environment variables prefixed with `DOTGEN_VAR_`. For example, `DOTGEN_VAR_CONTEXT=work dotgen plan` sets `${context}` to `work`. Environment variables take precedence over `varsFile`, even when set to an empty string.

## How files are selected

Sources are directories relative to the repo root (the parent of `.dotgen`). Missing sources are skipped only for interpolated paths like `bin/${OS}`.

- `symlink` (default) and `copy` work recursively. `symlink-dir` links the directory itself and disallows `exclude`.
- `exclude` uses source-relative [doublestar](https://github.com/bmatcuk/doublestar) globs. `dotPrefix` affects only the first path component.
- `when` uses the same names as interpolation, without `${}`: `OS`, `ARCH`, `HOSTNAME`, user variables like `context`, and environment variables like `env.ENABLE`. Every value must match exactly. For example, `env.ENABLE: "1"` requires `ENABLE=1`. A missing variable skips the rule, even if the expected value is `""`.
- The first matching variant in `prefer` wins. The unsuffixed file is the fallback.

## Templates

Variants resolve before template matching. In the example, `home/ssh/config.tmpl#linux` matches as `ssh/config.tmpl` and renders to `~/.ssh/config`. The first matching, non-excluded rule wins. A failed `when` skips the file.

Go templates have access to:

- Any user defined variable, for example `{{ var "context" }}`
- Any environment variable available to dotgen, for example `{{ var "env.HOME" }}` or `{{ env "HOME" }}`
- Built-ins: `{{ var "OS" }}`, `{{ var "ARCH" }}`, `{{ var "HOSTNAME" }}`

You can also access variables and built-ins directly using Go template syntax (`.Vars.context`, `.OS`, `.Arch`, `.Hostname`). These lookups are case-sensitive. Use lowercase keys in `.Vars`.

## Conflicts

Any conflict blocks the entire apply. Use `plan --force` to preview replacements and `apply --force` to replace files or symlinks, never directories or blocked parents.

Replacements are atomic per target, with no rollback. New directories use `0700`; copies and renders use `0600` plus the source's owner execute bit.

Exit codes: `0` success, `1` error, `2` conflicts.
