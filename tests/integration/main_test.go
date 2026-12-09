//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/grafana/grafana-postgresql-datasource/pkg/postgresql"
)

const host = "127.0.0.1"

type target struct {
	name      string
	port      int
	major     int
	timescale bool
}

var targets = []target{
	{name: "postgres-14", port: 35414, major: 14},
	{name: "postgres-15", port: 35415, major: 15},
	{name: "postgres-16", port: 35416, major: 16},
	{name: "postgres-17", port: 35417, major: 17},
	{name: "postgres-18", port: 35418, major: 18},
	{name: "postgres-19", port: 35419, major: 19},
	{name: "timescaledb-pg18", port: 35518, major: 18, timescale: true},
}

var testTimeRange = backend.TimeRange{
	From: time.Date(2023, 12, 24, 14, 0, 0, 0, time.UTC),
	To:   time.Date(2023, 12, 24, 15, 0, 0, 0, time.UTC),
}

func TestMain(m *testing.M) {
	if err := waitForTargets(2 * time.Minute); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"ca.crt", "other-ca.crt", "client.crt", "client.key"} {
		if _, err := os.Stat(filepath.Join(".certs", name)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

func waitForTargets(timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for _, tgt := range targets {
		for {
			err := selectOne(context.Background(), tgt)
			if err == nil {
				break
			}
			select {
			case <-deadline.C:
				return fmt.Errorf("target %s: %w", tgt.name, err)
			case <-ticker.C:
			}
		}
	}
	return nil
}

func selectOne(ctx context.Context, tgt target) error {
	ctx, cancel := context.WithTimeoutCause(ctx, time.Second, fmt.Errorf("select 1 on %s: attempt timed out after 1s", tgt.name))
	defer cancel()

	conn, err := pgx.Connect(ctx, adminConnString(tgt))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	var one int
	if err := conn.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("select 1: %w", err)
	}
	return nil
}

func forEachTarget(t *testing.T, f func(t *testing.T, tgt target)) {
	t.Helper()
	for _, tgt := range targets {
		t.Run(tgt.name, func(t *testing.T) {
			f(t, tgt)
		})
	}
}

func adminConnString(tgt target) string {
	return fmt.Sprintf("host=%s port=%d user=grafanatest password=grafanatest dbname=grafanadstest sslmode=disable", host, tgt.port)
}

func setupPool(t testing.TB, tgt target) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), adminConnString(tgt))
	if err != nil {
		t.Fatalf("pgxpool.New(%s) error = %v, want nil", tgt.name, err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func instanceSettings(t testing.TB, tgt target, jsonOverrides map[string]any) backend.DataSourceInstanceSettings {
	t.Helper()
	jsonData := map[string]any{
		"sslmode":                "disable",
		"tlsConfigurationMethod": "file-path",
		"maxOpenConns":           10,
		"maxIdleConns":           2,
		"connMaxLifetime":        14400,
	}
	maps.Copy(jsonData, jsonOverrides)

	raw, err := json.Marshal(jsonData)
	if err != nil {
		t.Fatalf("json.Marshal(%v) error = %v, want nil", jsonData, err)
	}

	return backend.DataSourceInstanceSettings{
		URL:                     net.JoinHostPort(host, strconv.Itoa(tgt.port)),
		User:                    "grafanatest",
		Database:                "grafanadstest",
		JSONData:                raw,
		DecryptedSecureJSONData: map[string]string{"password": "grafanatest"},
	}
}

type datasourceHandler interface {
	backend.QueryDataHandler
	backend.CheckHealthHandler
	instancemgmt.InstanceDisposer
}

type disposeOnce struct {
	datasourceHandler
	once sync.Once
}

func (d *disposeOnce) Dispose() {
	d.once.Do(d.datasourceHandler.Dispose)
}

func newDatasource(t testing.TB, settings backend.DataSourceInstanceSettings, rowLimit int64) datasourceHandler {
	t.Helper()
	cfg := config.NewGrafanaCfg(map[string]string{
		config.SQLRowLimit:                      strconv.FormatInt(rowLimit, 10),
		config.SQLMaxOpenConnsDefault:           "100",
		config.SQLMaxIdleConnsDefault:           "100",
		config.SQLMaxConnLifetimeSecondsDefault: "14400",
		config.UserFacingDefaultError:           "error",
	})
	ctx, cancel := context.WithCancelCause(config.WithGrafanaConfig(t.Context(), cfg))
	inst, err := postgresql.NewInstanceSettings(backend.NewLoggerWith("logger", "integration"))(ctx, settings)
	cancel(errors.New("instance factory returned"))
	if err != nil {
		t.Fatalf("NewInstanceSettings(%s) error = %v, want nil", settings.URL, err)
	}
	h, ok := inst.(datasourceHandler)
	if !ok {
		t.Fatalf("NewInstanceSettings(%s) = %T, want datasourceHandler", settings.URL, inst)
	}

	ds := &disposeOnce{datasourceHandler: h}
	t.Cleanup(ds.Dispose)
	return ds
}

func checkHealth(t testing.TB, ds datasourceHandler, settings backend.DataSourceInstanceSettings) *backend.CheckHealthResult {
	t.Helper()
	res, err := ds.CheckHealth(t.Context(), &backend.CheckHealthRequest{
		PluginContext: backend.PluginContext{
			DataSourceInstanceSettings: &settings,
			User:                       &backend.User{Role: "Admin"},
		},
	})
	if err != nil {
		t.Fatalf("CheckHealth(%s) error = %v, want nil", settings.URL, err)
	}
	return res
}

func query(t testing.TB, ds datasourceHandler, format, rawSQL string) backend.DataResponse {
	t.Helper()
	model, err := json.Marshal(map[string]string{"rawSql": rawSQL, "format": format})
	if err != nil {
		t.Fatalf("json.Marshal(%q) error = %v, want nil", rawSQL, err)
	}

	res, err := ds.QueryData(t.Context(), &backend.QueryDataRequest{
		Queries: []backend.DataQuery{{RefID: "A", JSON: model, TimeRange: testTimeRange}},
	})
	if err != nil {
		t.Fatalf("QueryData(%q) error = %v, want nil", rawSQL, err)
	}
	r, ok := res.Responses["A"]
	if !ok {
		t.Fatalf("QueryData(%q).Responses[A] = missing, want present", rawSQL)
	}
	return r
}

func certPath(t testing.TB, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join(".certs", name))
	if err != nil {
		t.Fatalf("filepath.Abs(%s) error = %v, want nil", name, err)
	}
	return path
}

func certContent(t testing.TB, name string) string {
	t.Helper()
	content, err := os.ReadFile(certPath(t, name))
	if err != nil {
		t.Fatalf("os.ReadFile(%s) error = %v, want nil", name, err)
	}
	return string(content)
}
