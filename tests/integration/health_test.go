//go:build integration

package integration

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestIntegrationHealthCheck(t *testing.T) {
	tests := []struct {
		name   string
		change func(*backend.DataSourceInstanceSettings)
		want   backend.HealthStatus
	}{
		{
			name:   "valid settings",
			change: func(*backend.DataSourceInstanceSettings) {},
			want:   backend.HealthStatusOk,
		},
		{
			name: "wrong password",
			change: func(s *backend.DataSourceInstanceSettings) {
				s.DecryptedSecureJSONData["password"] = "wrong-password"
			},
			want: backend.HealthStatusError,
		},
		{
			name: "unknown database",
			change: func(s *backend.DataSourceInstanceSettings) {
				s.Database = "no_such_database"
			},
			want: backend.HealthStatusError,
		},
	}

	forEachTarget(t, func(t *testing.T, tgt target) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				settings := instanceSettings(t, tgt, nil)
				tc.change(&settings)
				ds := newDatasource(t, settings, 1000)

				res := checkHealth(t, ds, settings)
				if res.Status != tc.want {
					t.Errorf("CheckHealth(%s) status = %v, want %v (message %q)", tc.name, res.Status, tc.want, res.Message)
				}
				if tc.want == backend.HealthStatusError && res.Message == "" {
					t.Errorf("CheckHealth(%s) message = %q, want non-empty", tc.name, res.Message)
				}
			})
		}
	})
}

func TestIntegrationHealthCheckUnreachable(t *testing.T) {
	settings := instanceSettings(t, targets[0], nil)
	settings.URL = "127.0.0.1:1"
	ds := newDatasource(t, settings, 1000)

	start := time.Now()
	res := checkHealth(t, ds, settings)
	elapsed := time.Since(start)
	if res.Status != backend.HealthStatusError {
		t.Errorf("CheckHealth(%s) status = %v, want %v (message %q)", settings.URL, res.Status, backend.HealthStatusError, res.Message)
	}
	if res.Message == "" {
		t.Errorf("CheckHealth(%s) message = %q, want non-empty", settings.URL, res.Message)
	}
	if elapsed >= 10*time.Second {
		t.Errorf("CheckHealth(%s) took %v, want less than 10s", settings.URL, elapsed)
	}
}

func TestIntegrationVersionDetection(t *testing.T) {
	const (
		versionSQL   = "SELECT current_setting('server_version_num')::int/100 as version"
		extensionSQL = "SELECT extversion FROM pg_extension WHERE extname = 'timescaledb'"
	)

	forEachTarget(t, func(t *testing.T, tgt target) {
		ds := newDatasource(t, instanceSettings(t, tgt, nil), 1000)

		res := query(t, ds, "table", versionSQL)
		if res.Error != nil {
			t.Fatalf("QueryData(%q) error = %v, want nil", versionSQL, res.Error)
		}
		if len(res.Frames) == 0 || len(res.Frames[0].Fields) == 0 || res.Frames[0].Rows() == 0 {
			t.Fatalf("QueryData(%q) frames = %v, want one row", versionSQL, res.Frames)
		}
		v, _ := res.Frames[0].Fields[0].ConcreteAt(0)
		if got, want := fmt.Sprint(v), strconv.Itoa(tgt.major*100); got != want {
			t.Errorf("QueryData(%q) = %s, want %s", versionSQL, got, want)
		}

		res = query(t, ds, "table", extensionSQL)
		if res.Error != nil {
			t.Fatalf("QueryData(%q) error = %v, want nil", extensionSQL, res.Error)
		}
		rows := 0
		if len(res.Frames) > 0 {
			rows = res.Frames[0].Rows()
		}
		want := 0
		if tgt.timescale {
			want = 1
		}
		if rows != want {
			t.Errorf("QueryData(%q) rows = %d, want %d", extensionSQL, rows, want)
		}
	})
}
