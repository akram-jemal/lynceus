# Contributing

Ideas, bug reports and code are all welcome.

## Report a wrong verdict

This is the most useful thing you can send. Open an [issue](https://github.com/akram-jemal/silentdrop/issues/new/choose) with the output of:

```sh
silentdrop the-website.com --evidence
```

The output can include private addresses from your network. Remove anything you would rather not share.

## Work on the code

You need [Go](https://go.dev/dl/).

```sh
go run .            # open the app
go test ./...       # run the tests, no internet needed
go vet ./...
gofmt -l .          # should print nothing
```

| Folder | Purpose |
| --- | --- |
| `internal/diagnose` | The checks and the verdicts |
| `internal/tui` | The interactive app |
| `internal/ui` | Drawing shared by the app and the commands |
| `internal/report` | Grades, saved reports and comparisons |
| `internal/cli` | Commands and options |
| `internal/catalog` | Groups of popular sites |
| `tools/demo` | Records the pictures in the README |

New verdicts need a case in `internal/diagnose/diagnose_test.go`. The tests run a small internet on your own machine, where a firewall can be placed at any step.

## Release

1. Add a section for the version to `CHANGELOG.md`.
2. Push a tag such as `v1.1.0`.

The release workflow runs the tests, builds every platform and publishes the files with their checksums.
