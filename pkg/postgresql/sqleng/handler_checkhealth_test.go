package sqleng

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/sqlds/v5/pool"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrToHealthCheckResult(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want *backend.CheckHealthResult
	}{
		{
			name: "without error",
			want: &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: "Internal Server Error"},
		},
		{
			name: "network error",
			err:  errors.Join(errors.New("foo"), &net.OpError{Op: "read", Net: "tcp", Err: errors.New("some op")}),
			want: &backend.CheckHealthResult{
				Status:      backend.HealthStatusError,
				Message:     "Network error: Failed to connect to the server. Error message: some op",
				JSONDetails: []byte(`{"errorDetailsLink":"https://grafana.com/docs/grafana/latest/datasources/postgres","verboseMessage":"foo\nread tcp: some op"}`),
			},
		},
		{
			name: "regular error",
			err:  errors.New("internal server error"),
			want: &backend.CheckHealthResult{
				Status:      backend.HealthStatusError,
				Message:     "internal server error",
				JSONDetails: []byte(`{"errorDetailsLink":"https://grafana.com/docs/grafana/latest/datasources/postgres","verboseMessage":"internal server error"}`),
			},
		},
		{
			name: "invalid port specifier error",
			err:  fmt.Errorf("%w %q: %w", ErrParsingPostgresURL, `"foo.bar.co"`, errors.New(`strconv.Atoi: parsing "foo.bar.co": invalid syntax`)),
			want: &backend.CheckHealthResult{
				Status:      backend.HealthStatusError,
				Message:     "Connection string error: error parsing postgres url",
				JSONDetails: []byte(`{"errorDetailsLink":"https://grafana.com/docs/grafana/latest/datasources/postgres","verboseMessage":"error parsing postgres url \"\\\"foo.bar.co\\\"\": strconv.Atoi: parsing \"foo.bar.co\": invalid syntax"}`),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ErrToHealthCheckResult(tt.err)
			require.Nil(t, err)
			assert.Equal(t, string(tt.want.JSONDetails), string(got.JSONDetails))
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCheckHealthPingError(t *testing.T) {
	openPool := func(ctx context.Context, _ struct{}) (*pgxpool.Pool, error) {
		return pgxpool.New(ctx, "postgres://grafana@127.0.0.1:1/grafana?connect_timeout=2")
	}
	closePool := func(p *pgxpool.Pool) error {
		p.Close()
		return nil
	}
	pools := pool.New(openPool, closePool, pool.Options{})
	handler := &DataSourceHandler{pools: pools, log: backend.NewLoggerWith("logger", "test"), userError: "internal error"}
	t.Cleanup(handler.Dispose)

	tests := []struct {
		name       string
		user       *backend.User
		wantPrefix string
	}{
		{name: "no user", user: nil, wantPrefix: "failed to connect to server - internal error"},
		{name: "viewer", user: &backend.User{Role: "Viewer"}, wantPrefix: "failed to connect to server - internal error"},
		{name: "admin", user: &backend.User{Role: "Admin"}, wantPrefix: "Network error: Failed to connect to the server"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &backend.CheckHealthRequest{PluginContext: backend.PluginContext{User: tt.user}}
			got, err := handler.CheckHealth(t.Context(), req)
			if err != nil {
				t.Fatalf("CheckHealth(%s) error = %v, want nil", tt.name, err)
			}
			if got.Status != backend.HealthStatusError || !strings.HasPrefix(got.Message, tt.wantPrefix) {
				t.Errorf("CheckHealth(%s) = %v %q, want %v with prefix %q", tt.name, got.Status, got.Message, backend.HealthStatusError, tt.wantPrefix)
			}
		})
	}
}
