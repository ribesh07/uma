package catalog

import "github.com/ribesh07/uma/internal/system"

// short names keep the list below readable
const (
	dnf    = system.DNF
	apt    = system.APT
	pacman = system.Pacman
	zypper = system.Zypper
	apk    = system.APK
	brew   = system.Brew
)

type recipes = map[system.PackageManager]Recipe

// pkgs is a recipe with packages only
func pkgs(names ...string) Recipe {
	return Recipe{Packages: names}
}

// lets the user run docker without sudo after the next login
const joinDockerGroup = `[ "$(id -u)" = 0 ] || $SUDO usermod -aG docker "$(id -un)"`

// Fedora has every package. AlmaLinux, Rocky and CentOS need the EPEL repo for some.
func needsEPEL(name string) []string {
	return []string{"dnf -q repoquery " + name + " | grep -q . || $SUDO dnf install -y epel-release"}
}

// Fedora ships Docker as moby-engine. Its relatives use the signed repo from docker.com.
var dockerForDNF = []string{
	`if dnf -q repoquery moby-engine | grep -q .; then`,
	`  docker_packages="moby-engine docker-cli docker-compose docker-buildx"`,
	`else`,
	`  $SUDO curl -fsSL https://download.docker.com/linux/rhel/docker-ce.repo -o /etc/yum.repos.d/docker-ce.repo`,
	`  docker_packages="docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin"`,
	`fi`,
}

// openSUSE runs one service per config file, and ships only a sample config.
// Tumbleweed and Leap name the sample differently.
var valkeyForZypper = []string{
	"if ! $SUDO test -e /etc/valkey/default.conf; then",
	"  sample=/etc/valkey/valkey.default.conf.template",
	"  $SUDO test -e $sample || sample=/etc/valkey/default.conf.example",
	"  $SUDO install -o root -g valkey -m 0640 $sample /etc/valkey/default.conf",
	`  printf '\npidfile /run/valkey/default.pid\nlogfile /var/log/valkey/default.log\ndir /var/lib/valkey/default/\n' |`,
	"    $SUDO tee -a /etc/valkey/default.conf >/dev/null",
	"fi",
	"enable valkey@default",
}

// Compose is only for machines that have Docker without it, so it is not in All.
// Docker from docker.com has its own compose package.
var Compose = Tool{
	ID: "compose", Name: "Docker Compose", Group: Tools,
	Recipes: recipes{
		dnf: {
			Before:   []string{"if rpm -q docker-ce >/dev/null 2>&1; then compose=docker-compose-plugin; else compose=docker-compose; fi"},
			Packages: []string{"$compose"},
		},
		apt: {
			Before: []string{
				"if dpkg-query -W docker-ce >/dev/null 2>&1; then compose=docker-compose-plugin",
				"elif apt-cache show docker-compose-v2 >/dev/null 2>&1; then compose=docker-compose-v2; else compose=docker-compose; fi",
			},
			Packages: []string{"$compose"},
		},
		pacman: pkgs("docker-compose"), zypper: pkgs("docker-compose"),
		apk: pkgs("docker-cli-compose"), brew: pkgs("docker-compose"),
	},
}

// NodeLibraries is what the Node.js builds of uma versions need, small systems lack it.
// Only uma install uses it, so it is not in All.
var NodeLibraries = Tool{
	ID: "node-libraries", Name: "Node.js libraries", Group: Tools,
	Recipes: recipes{
		dnf: pkgs("libatomic"), apt: pkgs("libatomic1"), pacman: pkgs("libatomic"),
		zypper: pkgs("libatomic1"), apk: pkgs("bash", "libstdc++", "libatomic"),
	},
}

// All is every tool uma can install. Add new tools here.
var All = []Tool{
	// languages
	{
		ID: "node", Name: "Node.js", Group: Languages, Note: "with npm", Bins: []string{"node"},
		Version: "node --version",
		Recipes: recipes{
			dnf: pkgs("nodejs", "npm"), apt: pkgs("nodejs", "npm"),
			pacman: pkgs("nodejs", "npm"), brew: pkgs("node"),
			zypper: pkgs("nodejs-default", "npm-default"), apk: pkgs("nodejs", "npm"),
		},
	},
	{
		ID: "python", Name: "Python 3", Group: Languages, Note: "with pip", Bins: []string{"pip3"},
		Version: "python3 --version",
		Recipes: recipes{
			dnf: pkgs("python3", "python3-pip"), apt: pkgs("python3", "python3-pip", "python3-venv"),
			pacman: pkgs("python", "python-pip"), brew: pkgs("python"),
			zypper: pkgs("python3", "python3-pip"), apk: pkgs("python3", "py3-pip"),
		},
	},
	{
		ID: "go", Name: "Go", Group: Languages, Bins: []string{"go"},
		Version: "go version",
		Recipes: recipes{
			dnf: pkgs("golang"), apt: pkgs("golang-go"), pacman: pkgs("go"), brew: pkgs("go"),
			zypper: pkgs("go"), apk: pkgs("go"),
		},
	},
	{
		ID: "rust", Name: "Rust", Group: Languages, Note: "with cargo", Bins: []string{"cargo"},
		Version: "cargo --version",
		Recipes: recipes{
			dnf: pkgs("rust", "cargo"), apt: pkgs("rustc", "cargo"), pacman: pkgs("rust"), brew: pkgs("rust"),
			zypper: pkgs("rust", "cargo"), apk: pkgs("rust", "cargo"),
		},
	},
	{
		ID: "java", Name: "Java JDK", Group: Languages, Bins: []string{"javac"},
		Version: "javac -version",
		Recipes: recipes{
			dnf: pkgs("java-devel"), apt: pkgs("default-jdk"),
			pacman: pkgs("jdk-openjdk"), brew: pkgs("openjdk"),
			zypper: pkgs("java-devel"), apk: pkgs("openjdk21-jdk"),
		},
	},
	{
		ID: "php", Name: "PHP", Group: Languages, Note: "with composer", Bins: []string{"composer"},
		Version: "php --version",
		Recipes: recipes{
			dnf: {Before: needsEPEL("composer"), Packages: []string{"php-cli", "composer"}}, apt: pkgs("php-cli", "composer"),
			pacman: pkgs("php", "composer"), brew: pkgs("php", "composer"),
			zypper: pkgs("php8-cli", "php-composer2"), apk: pkgs("composer"),
		},
	},

	// tools
	{
		ID: "docker", Name: "Docker", Group: Tools, Note: "with compose", Bins: []string{"docker"},
		Version: "docker --version",
		Recipes: recipes{
			dnf: {
				Before:   dockerForDNF,
				Packages: []string{"$docker_packages"},
				After:    []string{"enable docker", joinDockerGroup},
			},
			apt: {
				// Ubuntu and Debian use different names for compose
				Before: []string{
					"if apt-cache show docker-compose-v2 >/dev/null 2>&1; then compose=docker-compose-v2; else compose=docker-compose; fi",
				},
				Packages: []string{"docker.io", "$compose"},
				After:    []string{"enable docker", joinDockerGroup},
			},
			pacman: {
				Packages: []string{"docker", "docker-compose", "docker-buildx"},
				After:    []string{"enable docker", joinDockerGroup},
			},
			zypper: {
				Packages: []string{"docker", "docker-compose", "docker-buildx"},
				After:    []string{"enable docker", joinDockerGroup},
			},
			apk: {
				Packages: []string{"docker", "docker-cli-compose", "docker-cli-buildx"},
				After:    []string{"enable docker", `[ "$(id -u)" = 0 ] || $SUDO addgroup "$(id -un)" docker`},
			},
			brew: pkgs("--cask", "docker-desktop"),
		},
	},
	{
		ID: "git", Name: "Git", Group: Tools, Bins: []string{"git"},
		Version: "git --version",
		Recipes: recipes{
			dnf: pkgs("git"), apt: pkgs("git"), pacman: pkgs("git"), brew: pkgs("git"),
			zypper: pkgs("git"), apk: pkgs("git"),
		},
	},
	{
		ID: "gh", Name: "GitHub CLI", Group: Tools, Bins: []string{"gh"},
		Version: "gh --version",
		Recipes: recipes{
			dnf: {Before: needsEPEL("gh"), Packages: []string{"gh"}}, apt: pkgs("gh"),
			pacman: pkgs("github-cli"), brew: pkgs("gh"), zypper: pkgs("gh"), apk: pkgs("github-cli"),
		},
	},
	{
		ID: "build", Name: "Build tools", Group: Tools, Note: "gcc and make", Bins: []string{"make"},
		Version: "make --version",
		Recipes: recipes{
			dnf: pkgs("gcc", "gcc-c++", "make"), apt: pkgs("build-essential"),
			pacman: pkgs("base-devel"), brew: pkgs("make"),
			zypper: pkgs("gcc", "gcc-c++", "make"), apk: pkgs("build-base"),
		},
	},

	// databases
	{
		ID: "postgres", Name: "PostgreSQL", Group: Databases, Service: "postgres",
		Bins: []string{"postgres", "pg_ctlcluster"},
		Recipes: recipes{
			dnf: {
				Packages: []string{"postgresql-server", "postgresql"},
				After: []string{
					"$SUDO test -s /var/lib/pgsql/data/PG_VERSION || $SUDO postgresql-setup --initdb",
					"enable postgresql",
				},
			},
			apt: {Packages: []string{"postgresql"}, After: []string{"enable postgresql"}},
			pacman: {
				Packages: []string{"postgresql"},
				After: []string{
					`$SUDO test -s /var/lib/postgres/data/PG_VERSION || $SUDO setpriv --reuid=postgres --regid=postgres --init-groups initdb -D /var/lib/postgres/data`,
					"enable postgresql",
				},
			},
			// both set up the data folder on first start
			zypper: {Packages: []string{"postgresql-server", "postgresql"}, After: []string{"enable postgresql"}},
			apk:    {Packages: []string{"postgresql", "postgresql-client"}, After: []string{"enable postgresql"}},
			brew:   {Packages: []string{"postgresql@17"}, After: []string{"brew services start postgresql@17"}},
		},
	},
	{
		ID: "mariadb", Name: "MariaDB", Group: Databases, Note: "works with MySQL apps", Service: "mariadb",
		Bins: []string{"mariadbd"},
		Recipes: recipes{
			dnf: {Packages: []string{"mariadb-server"}, After: []string{"enable mariadb"}},
			apt: {Packages: []string{"mariadb-server"}, After: []string{"enable mariadb"}},
			pacman: {
				Packages: []string{"mariadb"},
				After: []string{
					"$SUDO test -d /var/lib/mysql/mysql || $SUDO mariadb-install-db --user=mysql --basedir=/usr --datadir=/var/lib/mysql",
					"enable mariadb",
				},
			},
			zypper: {Packages: []string{"mariadb"}, After: []string{"enable mariadb"}},
			apk: {
				Packages: []string{"mariadb", "mariadb-client"},
				After: []string{
					"$SUDO test -d /var/lib/mysql/mysql || $SUDO mariadb-install-db --user=mysql --datadir=/var/lib/mysql",
					"enable mariadb",
				},
			},
			brew: {Packages: []string{"mariadb"}, After: []string{"brew services start mariadb"}},
		},
	},
	{
		ID: "redis", Name: "Redis", Group: Databases, Note: "Valkey on some systems", Service: "redis",
		Bins: []string{"redis-server", "valkey-server"},
		Recipes: recipes{
			dnf:    {Packages: []string{"valkey"}, After: []string{"enable valkey"}},
			apt:    {Packages: []string{"redis-server"}, After: []string{"enable redis-server"}},
			pacman: {Packages: []string{"valkey"}, After: []string{"enable valkey"}},
			zypper: {Packages: []string{"valkey"}, After: valkeyForZypper},
			apk:    {Packages: []string{"redis"}, After: []string{"enable redis"}},
			brew:   {Packages: []string{"redis"}, After: []string{"brew services start redis"}},
		},
	},
	{
		ID: "mongodb", Name: "MongoDB", Group: Databases, Note: "Docker only", Service: "mongodb",
		Bins: []string{"mongod"},
	},
	{
		ID: "mssql", Name: "SQL Server", Group: Databases, Note: "Docker only, 2 GB memory", Service: "mssql",
		Bins: []string{"sqlservr"},
	},
}
