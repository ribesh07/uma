package external

// Port maps a container port to the preferred port on this machine
type Port struct {
	Container int
	Host      int
}

// Service is an open source system that uma runs in Docker
type Service struct {
	ID      string
	Name    string
	Note    string
	Group   string
	Image   string
	Ports   []Port // the first one is the main port
	Env     []string
	Volume  string // data folder inside the container
	Web     bool   // has a page to open in the browser
	Connect string // connection string, %d is the port on this machine
}

const (
	Databases = "Databases"
	Tools     = "Tools"
)

// All is every service uma can run. Add new services here.
// Passwords are for development, ports only listen on 127.0.0.1.
var All = []Service{
	{
		ID: "postgres", Name: "PostgreSQL", Group: Databases, Image: "postgres:17-alpine",
		Ports:   []Port{{Container: 5432, Host: 5432}},
		Env:     []string{"POSTGRES_PASSWORD=postgres"},
		Volume:  "/var/lib/postgresql/data",
		Connect: "postgres://postgres:postgres@localhost:%d/postgres",
	},
	{
		ID: "mariadb", Name: "MariaDB", Group: Databases, Image: "mariadb:11",
		Ports:   []Port{{Container: 3306, Host: 3306}},
		Env:     []string{"MARIADB_ROOT_PASSWORD=root", "MARIADB_DATABASE=dev"},
		Volume:  "/var/lib/mysql",
		Connect: "mysql://root:root@127.0.0.1:%d/dev",
	},
	{
		ID: "redis", Name: "Redis", Group: Databases, Image: "redis:8-alpine",
		Ports:   []Port{{Container: 6379, Host: 6379}},
		Volume:  "/data",
		Connect: "redis://localhost:%d",
	},
	{
		ID: "mongodb", Name: "MongoDB", Group: Databases, Image: "mongo:8",
		Ports:   []Port{{Container: 27017, Host: 27017}},
		Volume:  "/data/db",
		Connect: "mongodb://localhost:%d",
	},
	{
		// ACCEPT_EULA accepts Microsoft's license, Developer edition is free but not for production
		// the server refuses to start with a simple password
		ID: "mssql", Name: "SQL Server", Group: Databases, Note: "Developer edition, needs 2 GB memory",
		Image:   "mcr.microsoft.com/mssql/server:2025-CU11-ubuntu-22.04",
		Ports:   []Port{{Container: 1433, Host: 1433}},
		Env:     []string{"ACCEPT_EULA=Y", "MSSQL_SA_PASSWORD=Uma_dev_1433", "MSSQL_PID=Developer"},
		Volume:  "/var/opt/mssql",
		Connect: "sqlserver://sa:Uma_dev_1433@localhost:%d",
	},
	{
		ID: "dbx", Name: "DBX", Group: Tools, Note: "database client for 100+ databases", Image: "t8y2/dbx:latest",
		Ports:  []Port{{Container: 4224, Host: 4224}},
		Volume: "/app/data", Web: true,
	},
	{
		ID: "adminer", Name: "Adminer", Group: Tools, Note: "small SQL admin page", Image: "adminer:latest",
		Ports: []Port{{Container: 8080, Host: 8081}}, Web: true,
	},
	{
		ID: "redisinsight", Name: "RedisInsight", Group: Tools, Note: "browse Redis data", Image: "redis/redisinsight:latest",
		Ports: []Port{{Container: 5540, Host: 5540}}, Volume: "/data", Web: true,
	},
	{
		ID: "mailpit", Name: "Mailpit", Group: Tools, Note: "catches test emails, SMTP on 1025", Image: "axllent/mailpit:latest",
		Ports: []Port{{Container: 8025, Host: 8025}, {Container: 1025, Host: 1025}}, Web: true,
	},
}

// Find returns the service with this id
func Find(id string) (Service, bool) {
	for _, s := range All {
		if s.ID == id {
			return s, true
		}
	}
	return Service{}, false
}

// VolumeName is where the service keeps its data
func (s Service) VolumeName() string {
	return s.ContainerName() + "-data"
}

// ContainerName is also the host name other uma containers use
func (s Service) ContainerName() string {
	return "uma-" + s.ID
}
