package postgresql

import (
	"os"
	"strconv"

	"github.com/jackc/pgpassfile"
	"github.com/jackc/pgx/v5/pgconn"
)

func pgPassfileRefreshPath(hasConfiguredPassword bool) string {
	// A service can override both the password and the passfile.
	if hasConfiguredPassword || os.Getenv("PGPASSWORD") != "" || os.Getenv("PGSERVICE") != "" {
		return ""
	}
	return os.Getenv("PGPASSFILE")
}

func refreshPGPassfilePassword(path string, cc *pgconn.Config) {
	passfile, err := pgpassfile.ReadPassfile(path)
	if err != nil {
		return
	}
	host := cc.Host
	if network, _ := pgconn.NetworkAddress(host, cc.Port); network == "unix" {
		host = "localhost"
	}
	// Keep the startup password if the entry is missing or empty.
	if password := passfile.FindPassword(host, strconv.Itoa(int(cc.Port)), cc.Database, cc.User); password != "" {
		cc.Password = password
	}
}
