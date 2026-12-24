//go:build integration

package integration

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestIntegrationTLS(t *testing.T) {
	tests := []struct {
		name   string
		method string
		caFile string
		want   backend.HealthStatus
	}{
		{name: "file path with the test CA", method: "file-path", caFile: "ca.crt", want: backend.HealthStatusOk},
		{name: "file content with the test CA", method: "file-content", caFile: "ca.crt", want: backend.HealthStatusOk},
		{name: "file path with another CA", method: "file-path", caFile: "other-ca.crt", want: backend.HealthStatusError},
		{name: "file content with another CA", method: "file-content", caFile: "other-ca.crt", want: backend.HealthStatusError},
	}

	forEachTarget(t, func(t *testing.T, tgt target) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				jsonData := map[string]any{"sslmode": "verify-full", "tlsConfigurationMethod": tc.method}
				if tc.method == "file-path" {
					jsonData["sslRootCertFile"] = certPath(t, tc.caFile)
				}
				settings := instanceSettings(t, tgt, jsonData)
				if tc.method == "file-content" {
					settings.DecryptedSecureJSONData["tlsCACert"] = certContent(t, tc.caFile)
				}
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

func TestIntegrationDirectTLS(t *testing.T) {
	forEachTarget(t, func(t *testing.T, tgt target) {
		settings := instanceSettings(t, tgt, map[string]any{
			"sslmode":                "verify-full",
			"sslNegotiation":         "direct",
			"tlsConfigurationMethod": "file-path",
			"sslRootCertFile":        certPath(t, "ca.crt"),
		})
		ds := newDatasource(t, settings, 1000)

		want := backend.HealthStatusError
		if tgt.major >= 17 {
			want = backend.HealthStatusOk
		}

		res := checkHealth(t, ds, settings)
		if res.Status != want {
			t.Errorf("CheckHealth(%s) status = %v, want %v (message %q)", tgt.name, res.Status, want, res.Message)
		}
		if want == backend.HealthStatusError && res.Message == "" {
			t.Errorf("CheckHealth(%s) message = %q, want non-empty", tgt.name, res.Message)
		}
	})
}
