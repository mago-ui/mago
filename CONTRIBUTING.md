# Contributing

Thank you for helping. Mago is an early alpha, so reports of what breaks on your system are the most useful thing of all.

## Report a bug

[Open an issue](https://github.com/mago-ui/mago/issues/new/choose) with:

- what you did, what you expected and what happened;
- the output of `mago version` and `mago doctor`, run in your project;
- a screenshot if it looks wrong, and the smallest program that shows it if you can.

First look in the [known limitations](docs/limitations.md): what is there is known.

## Change the code

You need Go 1.27 or newer, and no C compiler.

```bash
go test ./...
scripts/crosscheck.sh        # builds and vets every system, checks that nothing uses cgo
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
```

CI runs the same on Linux, Windows and macOS, and the drivers' tests open real windows there. Lint also runs for each system: set `GOOS=windows` or `GOOS=darwin` to see what it finds in their drivers.

Some rules the code keeps:

- **No cgo, anywhere.** System libraries load at run time through `purego` or `syscall`.
- **Components follow Material 3**, the 2021 edition of its tokens; `m3/tokens_test.go` checks them. What M3 does not have is an extension, and its documentation says so.
- **Tests run without a screen.** Use `magotest`, and find widgets by role and label, as a screen reader would. Snapshots are in `testdata`; run with `MAGOTEST_UPDATE=1` to renew them, and look at the pictures before you commit them.
- **Changes that users see** go into [CHANGELOG.md](CHANGELOG.md), and into the [guide](docs/guide.md) or the [limitations](docs/limitations.md) when they change what those say.

Keep a pull request to one change, and say in it how you tested it, and on which systems.

## Test on Windows and macOS by hand

Some things only a person at a real computer can check: input methods, several monitors, the system's dialogs. [`testing/`](testing/README.md) has a kit with step by step instructions that needs no Go.

## License

By contributing, you agree that your contribution is licensed under the [Apache License 2.0](LICENSE).
