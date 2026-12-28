# Contributing to uma

Thank you for helping. Bug reports, ideas, documentation and code are all welcome.
Everyone here follows the [code of conduct](CODE_OF_CONDUCT.md).

## Report a bug or suggest an idea

Open an [issue](https://github.com/ribesh07/uma/issues/new/choose). For a bug, add the output of
`uma version` and `uma doctor`. Report security problems [privately](SECURITY.md) instead.

For a larger change, open an issue before you write code, so we can agree on the idea first.

## Set up

You need Git, Make and Go 1.26.4 or newer. Docker is needed to try most commands, but not to
run the tests.

```sh
git clone https://github.com/ribesh07/uma.git
cd uma
make build
./bin/uma doctor
```

## Where things are

| To add | Edit |
|---|---|
| A tool to install | `internal/catalog/tools.go` |
| Something uma itself needs | `modules/install/needs.go` |
| A Docker service | `external/services.go` |
| A command | a new folder in `modules/`, registered in `internal/app/app.go` |

[plan.md](plan.md) explains the design.

## Rules for the code

- Keep it simple and easy to change. Use short single-line `//` comments that say why.
- uma must be safe to stop at any time, and every install script must be safe to run twice.
- Ask before deleting anything, and never delete data without a separate question.
- Only remove packages, containers and volumes that uma created.
- Services listen on `127.0.0.1` only.

## Test

```sh
make fmt
go vet ./...
make test
```

Try changes to installing or uninstalling in a throwaway container, not on your own machine:

```sh
make build
docker run --rm -it -v "$PWD/bin/uma:/uma:ro" fedora:44 bash
/uma init --tools node
```

`uma init --tools node --dry-run` shows the script without running it.

## Send a pull request

1. Fork the repository and create a branch.
2. Make one change per pull request, with a test when the behaviour changes.
3. Update `README.md` when a command or key changes.
4. Say in the description what you changed, and which systems you tried it on.

Your contribution is published under the [MIT license](LICENSE).
