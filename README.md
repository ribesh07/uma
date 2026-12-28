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
- **Browse databases** with [DBX](https://github.com/t8y2/dbx), started for you.

## Install

You need Git, Make and Go 1.26.4 or newer to build uma.

```sh
git clone https://github.com/ribesh07/uma.git
cd uma
make build
sudo install bin/uma /usr/local/bin/uma
```

The result is one file that needs nothing else. To set up a machine without Go, run
`make release` elsewhere and copy the matching file from `bin/`.

## Quick start

```sh
uma init                          # pick from the list
uma services start postgres       # start PostgreSQL in Docker
uma dbx                           # open the DBX panel, press o for the browser
```

## Commands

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
| Databases | `postgres` `mariadb` `redis` `mongodb` (Docker only) |

If a database needs Docker and Docker is missing, uma installs Docker first.

**Stopping an install.** Press `Ctrl+C` once to finish the current tool and stop. Press it
again to leave right away; the current tool finishes in the background. Run `uma init`
again to continue.

### `uma docker`

A menu for all containers on your machine.

| Key | Action |
|---|---|
| `space` | Start or stop |
| `r` | Restart |
| `l` | Live logs, `esc` to go back |
| `enter` | Open a shell in the container |
| `/` | Find by name |
| `q` | Quit |

```sh
uma docker ps
uma docker logs -f <container>
uma docker start|stop|restart|shell <container>
```

### `uma services` and `uma dbx`

`uma services` shows every service uma can run. `uma dbx` starts DBX and shows only that one.

| Key | Action |
|---|---|
| `space` | Start or stop |
| `o` | Open in the browser |
| `l` | Live logs |
| `q` | Quit |

```sh
uma services start|stop|status|open|logs <service>
uma dbx start|stop|status|open|logs
```

| Service | Address |
|---|---|
| `postgres` | `postgres://postgres:postgres@localhost:5432/postgres` |
| `mariadb` | `mysql://root:root@127.0.0.1:3306/dev` |
| `redis` | `redis://localhost:6379` |
| `mongodb` | `mongodb://localhost:27017` |
| `dbx` | `http://localhost:4224` |
| `adminer` | `http://localhost:8081` |
| `redisinsight` | `http://localhost:5540` |
| `mailpit` | `http://localhost:8025`, SMTP on port 1025 |

If a port is busy, uma uses the next free one and shows the real address.

**Connecting from DBX or Adminer.** They run in Docker too, so use the container name as
the host, not `localhost`. For PostgreSQL that is host `uma-postgres`, port `5432`.

> These services are for development. Passwords are simple, Redis and MongoDB have none,
> and all ports accept connections from your own machine only.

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

On Windows, run `uma init` inside WSL. On other Linux systems the Docker features still
work once Docker is installed.

Versions are the ones your system ships. On AlmaLinux, Rocky and CentOS, Docker comes from
Docker's official repository, and some tools need EPEL.

## Common problems

**"your user cannot use docker yet"**: log out and in again after installing Docker, or run
`newgrp docker`.

**"docker is not running"**: run `sudo systemctl start docker`, or open Docker Desktop on macOS.

**A tool failed to install**: uma prints the log file. Logs are in `~/.local/state/uma/logs`.
Fix the cause and run `uma init` again.

**Delete a service and its data**: uma has no command for this yet. This cannot be undone:

```sh
docker rm -f uma-postgres
docker volume rm uma-postgres-data
```

## Development

```sh
make build      # build bin/uma
make test       # run the tests
make release    # build for Linux, macOS and Windows
```

| To add | Edit |
|---|---|
| A tool to install | `internal/catalog/tools.go` |
| A Docker service | `external/services.go` |
| A command | a new folder in `modules/`, registered in `internal/app/app.go` |

[plan.md](plan.md) explains the design and why stopping an install is safe.

## Not built yet

`uma doctor`, uninstall, Docker Compose projects, version managers, and `uma init` on
Windows without WSL.
