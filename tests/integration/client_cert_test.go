//go:build integration

package integration

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/jackc/pgx/v5/pgxpool"
)

const certRole = "cert_auth"

func TestIntegrationClientCertificate(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		clientCert bool
		wantErr    bool
	}{
		{name: "file content", method: "file-content", clientCert: true},
		{name: "file path", method: "file-path", clientCert: true},
		{name: "file content without a client certificate", method: "file-content", wantErr: true},
	}

	forEachTarget(t, func(t *testing.T, tgt target) {
		setup := setupPool(t, tgt)
		ensureCertRole(t, setup)

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				terminateBackends(t, setup, certRole)
				settings := clientCertSettings(t, tgt, tc.method, tc.clientCert)
				ds := newDatasource(t, settings, 1000)

				wantHealth := backend.HealthStatusOk
				if tc.wantErr {
					wantHealth = backend.HealthStatusError
				}
				if res := checkHealth(t, ds, settings); res.Status != wantHealth {
					t.Fatalf("CheckHealth(%s) status = %v, want %v (message %q)", tc.name, res.Status, wantHealth, res.Message)
				}

				const sql = "SELECT 1 AS v FROM pg_sleep(0.2)"
				res, err := ds.QueryData(t.Context(), queryRequest(t, sql, sql, sql, sql))
				if err != nil {
					t.Fatalf("QueryData(4 x %q) error = %v, want nil", sql, err)
				}
				if len(res.Responses) != 4 {
					t.Fatalf("QueryData(4 x %q) responses = %d, want 4", sql, len(res.Responses))
				}
				for refID, r := range res.Responses {
					if gotErr := r.Error != nil; gotErr != tc.wantErr {
						t.Errorf("QueryData(4 x %q) response %s error = %v, want error %t", sql, refID, r.Error, tc.wantErr)
					}
				}
				if tc.wantErr {
					return
				}
				if n := backendCount(t, setup, certRole); n < 2 {
					t.Errorf("QueryData(4 x %q) server connections = %d, want >= 2", sql, n)
				}
			})
		}
	})
}

func ensureCertRole(t testing.TB, setup *pgxpool.Pool) {
	t.Helper()
	const sql = `DO $$
BEGIN
	IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cert_auth') THEN
		CREATE ROLE cert_auth LOGIN;
	END IF;
END
$$`
	if _, err := setup.Exec(t.Context(), sql); err != nil {
		t.Fatalf("ensureCertRole(%s) error = %v, want nil", certRole, err)
	}
}

func clientCertSettings(t testing.TB, tgt target, method string, withClientCert bool) backend.DataSourceInstanceSettings {
	t.Helper()
	jsonData := map[string]any{"sslmode": "verify-full", "tlsConfigurationMethod": method}
	secure := map[string]string{}
	switch method {
	case "file-path":
		jsonData["sslRootCertFile"] = certPath(t, "ca.crt")
		if withClientCert {
			jsonData["sslCertFile"] = certPath(t, "client.crt")
			jsonData["sslKeyFile"] = certPath(t, "client.key")
		}
	case "file-content":
		secure["tlsCACert"] = certContent(t, "ca.crt")
		if withClientCert {
			secure["tlsClientCert"] = certContent(t, "client.crt")
			secure["tlsClientKey"] = certContent(t, "client.key")
		}
	default:
		t.Fatalf("clientCertSettings(%q) method = unknown, want file-path or file-content", method)
	}

	settings := instanceSettings(t, tgt, jsonData)
	settings.User = certRole
	settings.DecryptedSecureJSONData = secure
	return settings
}
