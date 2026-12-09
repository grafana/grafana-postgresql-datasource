//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/goleak"
)

const poolRole = "pool_lifecycle"

func TestIntegrationPoolLifecycle(t *testing.T) {
	forEachTarget(t, func(t *testing.T, tgt target) {
		setup := setupPool(t, tgt)
		ensureRole(t, setup)

		newPoolDatasource := func(t *testing.T) datasourceHandler {
			t.Helper()
			terminateBackends(t, setup, poolRole)
			checkGoroutineLeaks(t)
			t.Cleanup(func() {
				var n int
				if !waitFor(t, 10*time.Second, func() bool {
					n = backendCount(t, setup, poolRole)
					return n == 0
				}) {
					t.Errorf("Dispose() left %d server connections, want 0", n)
				}
			})
			return newDatasource(t, poolSettings(t, tgt), 10000)
		}

		t.Run("max open connections", func(t *testing.T) {
			ds := newPoolDatasource(t)

			const sql = "SELECT (SELECT count(*) FROM pg_stat_activity WHERE usename = current_user) AS conns FROM pg_sleep(0.2)"
			sqls := make([]string, 8)
			for i := range sqls {
				sqls[i] = sql
			}
			res, err := ds.QueryData(t.Context(), queryRequest(t, sqls...))
			if err != nil {
				t.Fatalf("QueryData(8 queries) error = %v, want nil", err)
			}

			if len(res.Responses) != len(sqls) {
				t.Fatalf("QueryData(8 queries) responses = %d, want %d", len(res.Responses), len(sqls))
			}
			var peak int64
			for refID, r := range res.Responses {
				if r.Error != nil {
					t.Fatalf("QueryData(8 queries) response %s error = %v, want nil", refID, r.Error)
				}
				peak = max(peak, int64Value(t, r))
			}
			if peak > 2 {
				t.Errorf("QueryData(8 queries, maxOpenConns 2) peak connections = %d, want <= 2", peak)
			}
		})

		t.Run("dispose waits for query in progress", func(t *testing.T) {
			ds := newPoolDatasource(t)

			const sql = "SELECT 1 AS v FROM pg_sleep(3)"
			type result struct {
				res *backend.QueryDataResponse
				err error
			}
			ctx, req := t.Context(), queryRequest(t, sql)
			done := make(chan result, 1)
			go func() {
				res, err := ds.QueryData(ctx, req)
				done <- result{res: res, err: err}
			}()

			var active int
			if !waitFor(t, 10*time.Second, func() bool {
				active = activeBackendCount(t, setup)
				return active == 1
			}) {
				t.Fatalf("QueryData(%q) active server connections = %d, want 1", sql, active)
			}
			select {
			case got := <-done:
				t.Fatalf("QueryData(%q) returned before Dispose() with error %v, want it in progress", sql, got.err)
			default:
			}

			ds.Dispose()

			var got result
			select {
			case got = <-done:
			case <-time.After(10 * time.Second):
				t.Fatalf("QueryData(%q) did not return within 10s of Dispose()", sql)
			}
			if got.err != nil {
				t.Fatalf("QueryData(%q) during Dispose() error = %v, want nil", sql, got.err)
			}
			r, ok := got.res.Responses["A"]
			if !ok {
				t.Fatalf("QueryData(%q) during Dispose() responses = %v, want refID A", sql, got.res.Responses)
			}
			if r.Error != nil {
				t.Fatalf("QueryData(%q) during Dispose() response error = %v, want nil", sql, r.Error)
			}
			if v := int64Value(t, r); v != 1 {
				t.Errorf("QueryData(%q) during Dispose() v = %d, want 1", sql, v)
			}
		})

		t.Run("dispose closes connections", func(t *testing.T) {
			ds := newPoolDatasource(t)

			const sql = "SELECT 1 FROM pg_sleep(0.2)"
			res, err := ds.QueryData(t.Context(), queryRequest(t, sql, sql))
			if err != nil {
				t.Fatalf("QueryData(2 x %q) error = %v, want nil", sql, err)
			}
			for refID, r := range res.Responses {
				if r.Error != nil {
					t.Fatalf("QueryData(2 x %q) response %s error = %v, want nil", sql, refID, r.Error)
				}
			}
			if n := backendCount(t, setup, poolRole); n < 1 {
				t.Fatalf("QueryData(2 x %q) left %d server connections, want >= 1", sql, n)
			}

			ds.Dispose()

			var n int
			if !waitFor(t, 10*time.Second, func() bool {
				n = backendCount(t, setup, poolRole)
				return n == 0
			}) {
				t.Errorf("Dispose() left %d server connections, want 0", n)
			}
		})

		t.Run("recovers after server ends connections", func(t *testing.T) {
			ds := newPoolDatasource(t)

			if r := query(t, ds, "table", "SELECT 1"); r.Error != nil {
				t.Fatalf("QueryData(%q) error = %v, want nil", "SELECT 1", r.Error)
			}
			if n := backendCount(t, setup, poolRole); n < 1 {
				t.Fatalf("backendCount(%s) after QueryData(%q) = %d, want >= 1", poolRole, "SELECT 1", n)
			}

			terminateBackends(t, setup, poolRole)

			_, _ = ds.QueryData(t.Context(), queryRequest(t, "SELECT 1"))

			if r := query(t, ds, "table", "SELECT 1"); r.Error != nil {
				t.Errorf("QueryData(%q) after pg_terminate_backend error = %v, want nil", "SELECT 1", r.Error)
			}
		})

		t.Run("cancelled query releases connection", func(t *testing.T) {
			ds := newPoolDatasource(t)

			const sql = "SELECT 1 FROM pg_sleep(30)"
			ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, errors.New("pool lifecycle: query timeout of 1s"))
			defer cancel()

			start := time.Now()
			res, err := ds.QueryData(ctx, queryRequest(t, sql, sql))
			elapsed := time.Since(start)
			if err == nil && (res.Responses["A"].Error == nil || res.Responses["B"].Error == nil) {
				t.Errorf("QueryData(2 x %q) with 1s timeout errors = %v, %v, want both non-nil", sql, res.Responses["A"].Error, res.Responses["B"].Error)
			}
			if elapsed >= 10*time.Second {
				t.Errorf("QueryData(2 x %q) with 1s timeout returned after %v, want < 10s", sql, elapsed)
			}

			const followUp = "SELECT 1"
			followCtx, followCancel := context.WithTimeoutCause(t.Context(), 10*time.Second, errors.New("pool lifecycle: follow-up query timeout of 10s"))
			defer followCancel()
			res, err = ds.QueryData(followCtx, queryRequest(t, followUp))
			if err != nil {
				t.Fatalf("QueryData(%q) after cancelled queries error = %v, want nil", followUp, err)
			}
			r, ok := res.Responses["A"]
			if !ok {
				t.Fatalf("QueryData(%q) after cancelled queries responses = %v, want refID A", followUp, res.Responses)
			}
			if r.Error != nil {
				t.Errorf("QueryData(%q) after cancelled queries error = %v, want nil", followUp, r.Error)
			}

			disposed := make(chan struct{})
			go func() {
				ds.Dispose()
				close(disposed)
			}()
			select {
			case <-disposed:
			case <-time.After(10 * time.Second):
				t.Fatalf("Dispose() after cancelled query did not return within 10s")
			}
		})
	})
}

func checkGoroutineLeaks(t testing.TB) {
	t.Helper()
	ignore := goleak.IgnoreCurrent()
	t.Cleanup(func() { goleak.VerifyNone(t, ignore) })
}

func ensureRole(t testing.TB, setup *pgxpool.Pool) {
	t.Helper()
	const sql = `DO $$
BEGIN
	IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'pool_lifecycle') THEN
		CREATE ROLE pool_lifecycle LOGIN PASSWORD 'pool_lifecycle';
	END IF;
END
$$`
	if _, err := setup.Exec(t.Context(), sql); err != nil {
		t.Fatalf("ensureRole(%s) error = %v, want nil", poolRole, err)
	}
}

func backendCount(t testing.TB, setup *pgxpool.Pool, role string) int {
	t.Helper()
	var n int
	// t.Cleanup calls this after t.Context is cancelled.
	ctx := context.WithoutCancel(t.Context())
	if err := setup.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE usename = $1", role).Scan(&n); err != nil {
		t.Fatalf("backendCount(%s) error = %v, want nil", role, err)
	}
	return n
}

func activeBackendCount(t testing.TB, setup *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := setup.QueryRow(t.Context(), "SELECT count(*) FROM pg_stat_activity WHERE usename = $1 AND state = 'active'", poolRole).Scan(&n); err != nil {
		t.Fatalf("activeBackendCount(%s) error = %v, want nil", poolRole, err)
	}
	return n
}

func waitFor(t testing.TB, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		if cond() {
			return true
		}
		select {
		case <-deadline.C:
			return false
		case <-ticker.C:
		}
	}
}

func terminateBackends(t testing.TB, setup *pgxpool.Pool, role string) {
	t.Helper()
	if _, err := setup.Exec(t.Context(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1", role); err != nil {
		t.Fatalf("pg_terminate_backend(%s) error = %v, want nil", role, err)
	}

	var n int
	if !waitFor(t, 10*time.Second, func() bool {
		n = backendCount(t, setup, role)
		return n == 0
	}) {
		t.Fatalf("pg_terminate_backend(%s) left %d server connections, want 0", role, n)
	}
}

func poolSettings(t testing.TB, tgt target) backend.DataSourceInstanceSettings {
	t.Helper()
	settings := instanceSettings(t, tgt, map[string]any{
		"sslmode":                "verify-full",
		"tlsConfigurationMethod": "file-content",
		"maxOpenConns":           2,
	})
	settings.User = poolRole
	settings.DecryptedSecureJSONData = map[string]string{
		"password":  poolRole,
		"tlsCACert": certContent(t, "ca.crt"),
	}
	return settings
}

func queryRequest(t testing.TB, rawSQL ...string) *backend.QueryDataRequest {
	t.Helper()
	req := &backend.QueryDataRequest{}
	for i, sql := range rawSQL {
		model, err := json.Marshal(map[string]string{"rawSql": sql, "format": "table"})
		if err != nil {
			t.Fatalf("json.Marshal(%q) error = %v, want nil", sql, err)
		}
		req.Queries = append(req.Queries, backend.DataQuery{
			RefID:     string(rune('A' + i)),
			JSON:      model,
			TimeRange: testTimeRange,
		})
	}
	return req
}

func int64Value(t testing.TB, r backend.DataResponse) int64 {
	t.Helper()
	if len(r.Frames) == 0 || len(r.Frames[0].Fields) == 0 || r.Frames[0].Rows() == 0 {
		t.Fatalf("response frames = %v, want one row", r.Frames)
	}
	v, ok := r.Frames[0].Fields[0].ConcreteAt(0)
	if !ok {
		t.Fatalf("response value = null, want a number")
	}
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	default:
		t.Fatalf("response value = %T, want int32 or int64", v)
		return 0
	}
}
