# CLI tests

```sh
go test ./e2e
go test ./e2e -run 'TestScripts/plan_template$' -v
```

Each `testdata/testscripts/*.txtar` is a [testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript) script followed by its fixtures and expected output. Scripts run in separate temporary directories. Set `HOME` under `$WORK` and use `cmpenv stdout plan.txt` to expand paths in expected output.

Use `exec dotgen plan` for success, `exitcode 1 dotgen plan` for errors, and `exitcode 2 dotgen plan` for conflicts. All three run `cmd.Execute` in a subprocess and capture stdout and stderr separately.
