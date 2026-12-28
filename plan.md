# Uma plan

One CLI to set up a developer machine and run the services around it.

## Commands

| Command | What it does |
|---|---|
| `uma install` | Install what uma itself needs, after one yes or no question |
| `uma init` | Pick languages, tools and databases from a list, then install them all |
| `uma docker` | Container menu: start, stop, restart, live logs, shell, and build, push and login for images |
| `uma dbx` | Start DBX (database client), show its link, open or stop it |
| `uma services` | The same panel for every service, with details, volume and delete |
| `uma compose` | Menu for Docker Compose projects, paste a new one, check it and start it |
| `uma versions` | Install and switch versions of Node.js, Python, Go and Java |
| `uma doctor` | Check the machine, change nothing |
| `uma uninstall` | Remove what uma installed |

Every menu also has plain subcommands for scripts, such as `uma docker logs <name>`,
`uma dbx stop` and `uma init --tools node,postgres`. Add `--dry-run` to `uma init`
to see the install scripts without running them.

## Folders

```
cmd/                  root command
internal/system/      OS and package manager detection, detached processes, paths
internal/catalog/     what can be installed, and the install script for each tool
internal/installer/   goroutines + channels engine, saved progress
internal/docker/      thin wrapper over the docker and docker compose commands
internal/versions/    language versions, through mise
internal/ui/          colours, questions and the shared live log view
external/             services uma runs in Docker (databases, DBX, ...)
modules/              one folder per uma command
```

## How installing works

```
            +-> package lane   (1 goroutine) --- docker ready ---+
 selected --|                                                    v
            +-> container lane (waits for docker, 3 goroutines) ---> events channel -> screen
```

- **Package lane is one at a time.** dnf, apt and pacman hold a system lock.
- **Container lane is parallel.** Image pulls do not block each other.
- **One failure does not stop the rest.** Each tool reports its own result.

## Why stopping is safe

1. Installs run in their own process group, so Ctrl+C does not reach dnf or apt.
2. Install output goes to a log file, not to a pipe. If uma or the terminal dies,
   the running install still finishes.
3. The first Ctrl+C finishes the current step and starts nothing new. The second one
   leaves right away, and the current step finishes in the background.
4. Progress is saved after each change (write temp file, then rename). The next
   `uma init` selects the unfinished tools again.
5. Every install script can be run again without harm.
6. A lock file stops two `uma init` runs at once. A second lock is held by the install
   itself, so if one is still finishing in the background, the next `uma init` waits for it.

## Decisions

- **Packages come from the system package manager.** No `curl | sh`. Versions are the
  ones your distro ships. The exception is Docker on AlmaLinux, Rocky and CentOS, which
  comes from Docker's own signed repo because those systems do not ship it.
- **Databases run in Docker by default.** Press `m` in the list to install on the system.
- **Services listen on 127.0.0.1 only**, with simple development passwords.
- **If a port is busy, the next free one is used.**
- **uma only manages containers it created**, marked with the label `dev.uma.managed`.
  `uma docker` is the exception: it is a menu for all your containers.
- **Data lives in named volumes**, so stopping a service never loses data. Deleting data is
  always a separate choice with its own question.
- **uma only removes packages it added.** Each install writes the packages that were missing
  before to `~/.local/state/uma/installed/`. Uninstall reads that list and nothing else.
- **Versions come from mise**, one tool for all languages. uma downloads it from its GitHub
  release, checks the sha256, and adds one marked line to the shell file.
- **Compose projects made in uma** live in `~/.local/share/uma/compose/<name>/`. They are checked
  with `docker compose config` before every start. A name that docker already knows is refused,
  because it would replace the containers of that project.
- **Docker does the login itself.** uma runs `docker login` in the terminal and never sees or
  stores a password. It only remembers the last image name of each folder, in `images.json`.
- **`uma install` reuses the installer engine**, with its own progress file, so it does not
  mix with an unfinished `uma init`.

## Supported systems

| System | Package manager |
|---|---|
| Fedora, AlmaLinux, Rocky, CentOS | dnf |
| Debian, Ubuntu, Mint, Pop!_OS | apt |
| Arch, Manjaro, EndeavourOS | pacman |
| openSUSE | zypper |
| Alpine | apk |
| macOS | brew |

On other Linux systems, `uma docker`, `uma dbx`, `uma services` and the Docker databases in
`uma init` still work when Docker is installed. On Windows, use WSL for `uma install` and `uma init`.
`make release` builds one file per system that needs nothing else installed.

## Adding things

- New tool to install: add an entry in `internal/catalog/tools.go`.
- Something uma itself needs: add it in `modules/install/needs.go`.
- New package manager: add it in `internal/system/platform.go` and `internal/catalog/`.
- New Docker service: add an entry in `external/services.go`.
- New command: add a folder in `modules/` and register it in `internal/app/app.go`.

## Steps

- [x] system, catalog, docker, external packages
- [x] installer engine with tests: order, failure, stop, resume
- [x] `uma init`
- [x] `uma docker`
- [x] `uma services` and `uma dbx`
- [x] `uma doctor`, `uma uninstall`, `uma compose`, `uma versions`
- [x] SQL Server, service details with delete
- [x] `uma install`
- [x] new and edit in `uma compose`
- [x] build, push and login in `uma docker`
- [x] real installs in throwaway containers, menus driven in a real terminal

## Later

Windows installs without WSL.
