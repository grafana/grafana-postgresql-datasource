package postgresql

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana-postgresql-datasource/pkg/postgresql/sqleng"
)

func TestApplyPoolConfig(t *testing.T) {
	// Regression test for https://github.com/grafana/grafana/issues/119810:
	// maxOpenConns=0 must not produce "MaxSize must be >= 1" from pgxpool.
	t.Run("MaxOpenConns=0 leaves MaxConns unset so pgxpool uses its default", func(t *testing.T) {
		cfg := &pgxpool.Config{}
		applyPoolConfig(cfg, sqleng.JsonData{MaxOpenConns: 0})
		// MaxConns=0 tells pgxpool to apply its own default (max(4, NumCPU)).
		// Passing 0 directly to pgxpool.NewWithConfig would propagate to puddle
		// as MaxSize=0 and fail with "MaxSize must be >= 1".
		require.Equal(t, int32(0), cfg.MaxConns)
	})

	t.Run("MaxOpenConns>0 sets MaxConns", func(t *testing.T) {
		cfg := &pgxpool.Config{}
		applyPoolConfig(cfg, sqleng.JsonData{MaxOpenConns: 10})
		require.Equal(t, int32(10), cfg.MaxConns)
	})

	t.Run("negative MaxOpenConns leaves MaxConns unset", func(t *testing.T) {
		cfg := &pgxpool.Config{}
		applyPoolConfig(cfg, sqleng.JsonData{MaxOpenConns: -1})
		require.Equal(t, int32(0), cfg.MaxConns)
	})

	t.Run("ConnMaxLifetime>0 sets MaxConnLifetime", func(t *testing.T) {
		cfg := &pgxpool.Config{}
		applyPoolConfig(cfg, sqleng.JsonData{ConnMaxLifetime: 30})
		require.Equal(t, 30*time.Second, cfg.MaxConnLifetime)
	})

	// Regression test for https://github.com/grafana/grafana/issues/131104:
	// connMaxLifetime<=0 means no limit and must not expire connections on acquire.
	for _, lifetime := range []int{0, -1} {
		t.Run(fmt.Sprintf("ConnMaxLifetime=%d does not expire connections", lifetime), func(t *testing.T) {
			cfg, err := pgxpool.ParseConfig("postgres://user@127.0.0.1/db?sslmode=disable")
			require.NoError(t, err)
			cfg.ConnConfig.DialFunc = dialFakePostgres
			applyPoolConfig(cfg, sqleng.JsonData{ConnMaxLifetime: lifetime})

			pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
			require.NoError(t, err)
			defer pool.Close()

			conn, err := pool.Acquire(t.Context())
			require.NoError(t, err)
			conn.Release()
		})
	}
}

func TestPoolRefreshesPGPassfile(t *testing.T) {
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGSERVICE", "")
	t.Setenv("PGPORT", "5432")

	cert, _ := selfSignedPEM(t)
	tests := []struct {
		name string
		ds   sqleng.DataSourceInfo
	}{
		{
			name: "PGPASSFILE with TLS",
			ds: sqleng.DataSourceInfo{
				URL: "localhost:5432",
				JsonData: sqleng.JsonData{
					Mode:                "verify-ca",
					ConfigurationMethod: "file-content",
				},
				DecryptedSecureJSONData: map[string]string{"tlsCACert": cert},
			},
		},
		{
			name: "Unix socket",
			ds: sqleng.DataSourceInfo{
				URL:      "/var/run/postgresql",
				JsonData: sqleng.JsonData{Mode: "disable"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			passfile := filepath.Join(t.TempDir(), "pgpass")
			t.Setenv("PGPASSFILE", passfile)
			ds := tt.ds
			ds.User = "u"
			ds.Database = "db"

			writeTestPGPassfile(t, passfile, "initial")
			cfg := postgresPoolConfigForTest(t, ds)
			require.Equal(t, "initial", cfg.ConnConfig.Password)
			require.NotNil(t, cfg.BeforeConnect)

			for _, password := range []string{"rotated", "rotated-again"} {
				writeTestPGPassfile(t, passfile, password)
				// Start with pgxpool's original snapshot, not a fresh ParseConfig.
				cc := cfg.ConnConfig.Copy()
				require.NoError(t, cfg.BeforeConnect(t.Context(), cc))
				require.Equal(t, password, cc.Password)
				require.Equal(t, "initial", cfg.ConnConfig.Password)
			}

			for _, contents := range []string{"otherhost:5432:db:u:other-password\n", "localhost:5432:db:u:\n"} {
				require.NoError(t, os.WriteFile(passfile, []byte(contents), 0o600))
				cc := cfg.ConnConfig.Copy()
				require.NoError(t, cfg.BeforeConnect(t.Context(), cc))
				require.Equal(t, "initial", cc.Password)
			}
			require.NoError(t, os.Remove(passfile))
			cc := cfg.ConnConfig.Copy()
			require.NoError(t, cfg.BeforeConnect(t.Context(), cc))
			require.Equal(t, "initial", cc.Password)
		})
	}
}

func TestPoolPGPassfileRefreshPreservesOtherCredentialSources(t *testing.T) {
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGSERVICE", "")
	passfile := filepath.Join(t.TempDir(), "pgpass")
	t.Setenv("PGPASSFILE", passfile)
	writeTestPGPassfile(t, passfile, "from-pgpassfile")

	dir := t.TempDir()
	servicePassfile := filepath.Join(dir, "service-pgpass")
	writeTestPGPassfile(t, servicePassfile, "initial")
	servicefile := filepath.Join(dir, "pg_service.conf")
	require.NoError(t, os.WriteFile(servicefile, []byte("[test]\npassfile="+servicePassfile+"\n"), 0o600))

	tests := []struct {
		name           string
		inlinePassword string
		env            map[string]string
		rotatePassfile string
	}{
		{
			name:           "inline",
			inlinePassword: "initial",
		},
		{
			name: "PGPASSWORD",
			env:  map[string]string{"PGPASSWORD": "initial"},
		},
		{
			name:           "service passfile",
			env:            map[string]string{"PGSERVICE": "test", "PGSERVICEFILE": servicefile},
			rotatePassfile: servicePassfile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			ds := sqleng.DataSourceInfo{
				URL: "localhost:5432", User: "u", Database: "db",
				JsonData:                sqleng.JsonData{Mode: "disable"},
				DecryptedSecureJSONData: map[string]string{"password": tt.inlinePassword},
			}
			cfg := postgresPoolConfigForTest(t, ds)
			cc := cfg.ConnConfig.Copy()
			require.Equal(t, "initial", cc.Password)
			if tt.rotatePassfile != "" {
				writeTestPGPassfile(t, tt.rotatePassfile, "rotated")
			}
			require.NotNil(t, cfg.BeforeConnect)
			require.NoError(t, cfg.BeforeConnect(t.Context(), cc))
			require.Equal(t, "initial", cc.Password)
		})
	}
}

func postgresPoolConfigForTest(t *testing.T, ds sqleng.DataSourceInfo) *pgxpool.Config {
	t.Helper()
	logger := log.New()
	tlsManager := newTLSManager(logger)
	tls, err := tlsManager.getTLSSettings(ds)
	require.NoError(t, err)
	defer func() {
		tlsManager.cleanupCertFiles(tls)
		if tls.RootCertFile != "" {
			require.NoFileExists(t, tls.RootCertFile)
		}
	}()
	connStr, err := generateConnectionString(ds, tls, logger)
	require.NoError(t, err)
	pools, handler, err := newPostgres(t.Context(), "error", 1000, 0, ds, connStr, logger, backend.DataSourceInstanceSettings{})
	require.NoError(t, err)
	t.Cleanup(handler.Dispose)
	return sharedPool(t, pools).Config()
}

func writeTestPGPassfile(t *testing.T, path, password string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte("localhost:5432:db:u:"+password+"\n"), 0o600))
}

func dialFakePostgres(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer func() { _ = server.Close() }()
		backend := pgproto3.NewBackend(server, server)
		if _, err := backend.ReceiveStartupMessage(); err != nil {
			return
		}
		backend.Send(&pgproto3.AuthenticationOk{})
		backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if err := backend.Flush(); err != nil {
			return
		}
		for {
			if _, err := backend.Receive(); err != nil {
				return
			}
		}
	}()
	return client, nil
}
