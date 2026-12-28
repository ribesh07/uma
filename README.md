# uma

Set up a developer machine and run its databases and tools from one terminal command.

```
uma init

Languages
> [x] Node.js               with npm
  [ ] Go                                                installed

Tools
  [x] Docker                with compose

Databases
  [x] PostgreSQL    docker
  [ ] Redis         system  Valkey on some systems

space select  ·  m docker/system  ·  enter install  ·  q quit
```

- **Install** languages, tools and databases with your own package manager.
- **Stop at any time.** Unfinished tools are selected again on the next run.
- **Manage containers** from a menu: start, stop, logs, shell.
- **Manage Compose projects** and **switch versions** of Node.js, Python, Go and Java.
- **Clean up again.** uma removes what it installed, and nothing else.
- **Browse databases** with [DBX](https://github.com/t8y2/dbx), started for you.

## Install

You need Git, Make and Go 1.26.4 or newer to build uma.

```sh
git clone https://github.com/ribesh07/uma.git
cd uma
make install
```

This builds uma, copies it to `/usr/local/bin`, and then runs `uma install`, which shows
what uma still needs on this machine and asks once before it installs all of it:

```
uma needs:
  ✗ Docker             will be installed, with Compose
  ✗ Version manager    mise, will be downloaded to ~/.local/bin and added to your shell
  ✓ Node.js libraries  ready

Install all of it now? [y/N]
```

Answer `n` to skip it. You can run `uma install` again at any time.

**A machine without Go:** run `make release` elsewhere, copy the matching file from `bin/`
to `/usr/local/bin/uma`, then run `uma install`.

## Quick start

```sh
uma init                          # pick from the list
uma services start postgres       # start PostgreSQL in Docker
uma dbx                           # open the DBX panel, press o for the browser
```

## Commands

| Command | What it does |
|---|---|
| `uma install` | Install what uma itself needs |
| `uma init` | Install languages, tools and databases |
| `uma versions` | Install and switch versions of Node.js, Python, Go and Java |
| `uma services`, `uma dbx` | Run databases and their tools in Docker |
| `uma docker` | Menu for all containers, and build and push images |
| `uma compose` | Menu for Docker Compose projects |
| `uma doctor` | Check the machine for problems |
| `uma uninstall` | Remove what uma installed |

### `uma install`

Checks for Docker, Docker Compose, the version manager and the system libraries that newer
Node.js versions need. Missing ones are installed, and Docker is started if it is stopped. Use `uma install --yes` in scripts. Run it without
`sudo`; it asks for your password when needed.

### `uma init`

Installs what you select. Tools that are already installed are skipped.

| Key | Action |
|---|---|
| `↑` `↓` | Move |
| `space` | Select |
| `m` | Switch a database between Docker and a normal system install |
| `enter` | Install |
| `q` | Quit |

Without the menu:

```sh
uma init --tools node,python,postgres     # databases go to Docker
uma init --tools postgres --system        # install PostgreSQL on the system
uma init --tools docker --dry-run         # show the script, change nothing
```

| Group | Names for `--tools` |
|---|---|
| Languages | `node` `python` `go` `rust` `java` `php` |
| Tools | `docker` `git` `gh` `build` |
| Databases | `postgres` `mariadb` `redis` `mongodb` (Docker only) `mssql` (Docker only) |

If a database needs Docker and Docker is missing, uma installs Docker first.

**Stopping an install.** Press `Ctrl+C` once to finish the current tool and stop. Press it
again to leave right away; the current tool finishes in the background. Run `uma init`
again to continue.

### `uma versions`

`uma init` installs the version your system ships. Use this when you need another one.

```sh
uma versions                      # menu
uma versions list node            # versions you can install
uma versions use node@22          # install it and make it the default
uma versions use node@22 --here   # only for the current folder
uma versions remove node@22
```

It uses [mise](https://mise.jdx.dev), which uma downloads after asking. Open a new terminal
after the first setup. If a version says a library is missing, run `uma install`.

### `uma docker`

A menu for all containers on your machine.

| Key | Action |
|---|---|
| `space` | Start or stop |
| `r` | Restart |
| `l` | Live logs, `esc` to go back |
| `enter` | Open a shell in the container |
| `/` | Find by name |
| `b` | Build an image from the Dockerfile in the folder where you started uma |
| `p` | Push that image |
| `q` | Quit |

```sh
uma docker ps
uma docker logs -f <container>
uma docker start|stop|restart|shell <container>
```

**Build and push.** Go to a project folder with a Dockerfile:

```sh
uma docker build                  # asks for a name and tag, then offers to push
uma docker push                   # suggests the last image of this folder
uma docker build my-app:1.0       # the same without questions
uma docker push my-app:1.0
uma docker login                  # Docker Hub, or: uma docker login ghcr.io
```

`push` logs in first when needed; Docker asks for the password, uma never sees it. An image
without an owner gets your Docker Hub name, so `my-app:1.0` becomes `<you>/my-app:1.0`. For
another registry use the full name, like `ghcr.io/me/my-app:1.0`. Use
`uma docker build -f <file>` for a Dockerfile with another name.

> New repositories on Docker Hub are public by default. uma warns you when a `.env` file can end
> up inside the image.

### `uma compose`

A menu for all Docker Compose projects on your machine, and a place to make new ones.

| Key | Action |
|---|---|
| `space` | Start or stop |
| `u` | Create or update from the compose file |
| `r` | Restart |
| `l` | Live logs of all its containers |
| `enter` | Show its containers |
| `n` | New project: paste a compose file |
| `e` | Edit a project made with `n` |
| `x` | Remove its containers, volumes are kept. Press it again to delete a project made with `n` |
| `q` | Quit |

```sh
uma compose ls
uma compose new
uma compose edit <project>
uma compose up|start|stop|restart|logs|down [project]
```

**A new project.** Press `n` and type a name. Your editor opens: paste the compose file, save
and close it. uma then

1. asks for every `${VARIABLE}` that has no value, and saves the answers in `.env`
2. checks the file and shows `✓ Valid`, or the error so you can edit it again
3. asks if it should start now

Each project has its own folder, `~/.local/share/uma/compose/<name>/`, with `compose.yaml` and
`.env`. A path like `./data` in the compose file is inside that folder. uma uses the editor in
`$VISUAL` or `$EDITOR`, or else nano, vim or vi.

### `uma services` and `uma dbx`

`uma services` shows every service uma can run. `uma dbx` starts DBX and shows only that one.

| Key | Action |
|---|---|
| `enter` | Details, volume and delete |
| `space` | Start or stop |
| `o` | Open in the browser |
| `l` | Live logs |
| `q` | Quit |

```sh
uma services start|stop|status|open|logs|remove <service>
uma dbx start|stop|status|open|logs|remove
```

**Deleting.** Press `enter` on a service to see its volume and size. From there you can
delete the service and keep its data, or delete the volume too. uma asks first. The same
without the menu:

```sh
uma services remove postgres          # the data is kept for the next start
uma services remove postgres --data   # deletes the data, this cannot be undone
```

| Service | Address |
|---|---|
| `postgres` | `postgres://postgres:postgres@localhost:5432/postgres` |
| `mariadb` | `mysql://root:root@127.0.0.1:3306/dev` |
| `redis` | `redis://localhost:6379` |
| `mongodb` | `mongodb://localhost:27017` |
| `mssql` | `sqlserver://sa:Uma_dev_1433@localhost:1433` |
| `dbx` | `http://localhost:4224` |
| `adminer` | `http://localhost:8081` |
| `redisinsight` | `http://localhost:5540` |
| `mailpit` | `http://localhost:8025`, SMTP on port 1025 |

If a port is busy, uma uses the next free one and shows the real address.

**Connecting from DBX or Adminer.** They run in Docker too, so use the container name as
the host, not `localhost`. For PostgreSQL that is host `uma-postgres`, port `5432`.

**SQL Server** needs about 2 GB of free memory. uma runs the free Developer edition and
accepts Microsoft's licence terms for you by setting `ACCEPT_EULA=Y`.

> These services are for development. Passwords are simple, Redis and MongoDB have none,
> and all ports accept connections from your own machine only.

### `uma doctor`

Checks your system, Docker and tools, and prints a command to fix each problem. It changes
nothing.

### `uma uninstall`

Lists only what uma installed. Anything that was on the machine before is not listed.

```sh
uma uninstall                    # pick from a list
uma uninstall node redis
uma uninstall postgres --data    # also delete its data
```

On Debian and Ubuntu, some packages can stay because others recommend them. After removing
Java on Debian, for example, a small Java runtime is left.

### Other commands

```sh
uma uuid                  # print a new UUID
uma version
uma completion bash       # also zsh, fish, powershell
```

## Supported systems

| System | Package manager | Tested with real installs |
|---|---|---|
| Fedora, AlmaLinux (also Rocky, CentOS) | dnf | Fedora, AlmaLinux |
| Debian, Ubuntu (also Mint, Pop!_OS) | apt | Debian, Ubuntu |
| Arch (also Manjaro, EndeavourOS) | pacman | Arch |
| openSUSE Tumbleweed and Leap | zypper | Both |
| Alpine | apk | Yes |
| macOS | brew | Not yet |

On Windows, run `uma install` and `uma init` inside WSL. On other Linux systems the Docker features still
work once Docker is installed.

Versions are the ones your system ships. On AlmaLinux, Rocky and CentOS, Docker comes from
Docker's official repository, and some tools need EPEL.

## Common problems

Run `uma doctor` first.

**"your user cannot use docker yet"**: log out and in again after installing Docker, or run
`newgrp docker`.

**"docker is not running"**: run `uma install` to start it, or open Docker Desktop on macOS.

**A tool failed to install**: uma prints the log file. Logs are in `~/.local/state/uma/logs`.
Fix the cause and run `uma init` again.

## Development

```sh
make build      # build bin/uma-<version>, bin/uma points to it
make install    # build, copy to /usr/local/bin, run uma install
make test       # run the tests
make release    # build for Linux, macOS and Windows, like bin/uma-1.1.0-linux-amd64
make licenses   # update THIRD_PARTY_LICENSES, make release does this too
```

The version is set in `cmd/version.go`.

| To add | Edit |
|---|---|
| A tool to install | `internal/catalog/tools.go` |
| Something uma itself needs | `modules/install/needs.go` |
| A Docker service | `external/services.go` |
| A command | a new folder in `modules/`, registered in `internal/app/app.go` |

[plan.md](plan.md) explains the design and why stopping an install is safe.

## Contributing

Bug reports, ideas and pull requests are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md).
Report security problems privately, as described in [SECURITY.md](SECURITY.md).

## Thanks

Thanks to **[DBX](https://github.com/t8y2/dbx)** by [t8y2](https://github.com/t8y2), the
open source database client behind `uma dbx`. It works with 100+ databases and also comes as a
desktop app: see [dbxio.com](https://dbxio.com). If you like it, give the project a star.

uma also builds on these projects:

- [mise](https://github.com/jdx/mise) switches language versions in `uma versions`
- [Adminer](https://github.com/vrana/adminer), [RedisInsight](https://github.com/redis/RedisInsight)
  and [Mailpit](https://github.com/axllent/mailpit) run as services
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Cobra](https://github.com/spf13/cobra)
  power the menus and commands

uma is a separate project and is not made or endorsed by them. Each one has its own license.

## Not built yet

`uma init` on Windows without WSL.

## License

[MIT](LICENSE). The libraries inside uma have their own licenses, see
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
