package postgresql

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/config"
	"github.com/grafana/grafana-postgresql-datasource/pkg/postgresql/sqleng"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test getTLSSettings.
func TestGetTLSSettings(t *testing.T) {
	mockValidateCertFilePaths()
	t.Cleanup(resetValidateCertFilePaths)

	updatedTime := time.Now()

	testCases := []struct {
		desc           string
		expErr         string
		jsonData       sqleng.JsonData
		secureJSONData map[string]string
		uid            string
		tlsSettings    tlsSettings
		updated        time.Time
	}{
		{
			desc:    "Custom TLS authentication disabled",
			updated: updatedTime,
			jsonData: sqleng.JsonData{
				Mode:                "disable",
				RootCertFile:        "i/am/coding/ca.crt",
				CertFile:            "i/am/coding/client.crt",
				CertKeyFile:         "i/am/coding/client.key",
				ConfigurationMethod: "file-path",
			},
			tlsSettings: tlsSettings{Mode: "disable"},
		},
		{
			desc:        "Direct TLS negotiation with TLS disabled",
			jsonData:    sqleng.JsonData{Mode: "disable", SSLNegotiation: "direct"},
			tlsSettings: tlsSettings{Mode: "disable"},
		},
		{
			desc:        "Direct TLS negotiation",
			jsonData:    sqleng.JsonData{Mode: "require", SSLNegotiation: "direct"},
			tlsSettings: tlsSettings{Mode: "require", Negotiation: "direct"},
		},
		{
			desc:        "Postgres TLS negotiation",
			jsonData:    sqleng.JsonData{Mode: "require", SSLNegotiation: "postgres"},
			tlsSettings: tlsSettings{Mode: "require", Negotiation: "postgres"},
		},
		{
			desc:     "Unknown TLS negotiation",
			jsonData: sqleng.JsonData{Mode: "require", SSLNegotiation: "Direct"},
			expErr:   `invalid sslNegotiation "Direct"`,
		},
		{
			desc:    "Custom TLS authentication with file path",
			updated: updatedTime.Add(time.Minute),
			jsonData: sqleng.JsonData{
				Mode:                "verify-full",
				ConfigurationMethod: "file-path",
				RootCertFile:        "i/am/coding/ca.crt",
				CertFile:            "i/am/coding/client.crt",
				CertKeyFile:         "i/am/coding/client.key",
			},
			tlsSettings: tlsSettings{
				Mode:                "verify-full",
				ConfigurationMethod: "file-path",
				RootCertFile:        "i/am/coding/ca.crt",
				CertFile:            "i/am/coding/client.crt",
				CertKeyFile:         "i/am/coding/client.key",
			},
		},
	}
	for _, tt := range testCases {
		t.Run(tt.desc, func(t *testing.T) {
			var settings tlsSettings
			var err error
			mng := TLSManager{
				logger: backend.NewLoggerWith("logger", "tsdb.postgres"),
			}

			ds := sqleng.DataSourceInfo{
				JsonData:                tt.jsonData,
				DecryptedSecureJSONData: tt.secureJSONData,
				UID:                     tt.uid,
				Updated:                 tt.updated,
			}

			settings, err = mng.getTLSSettings(ds)

			if tt.expErr == "" {
				require.NoError(t, err, tt.desc)
				assert.Equal(t, tt.tlsSettings, settings)
			} else {
				require.Error(t, err, tt.desc)
				assert.True(t, strings.HasPrefix(err.Error(), tt.expErr),
					fmt.Sprintf("%s: %q doesn't start with %q", tt.desc, err, tt.expErr))
			}
		})
	}
}

func mockValidateCertFilePaths() {
	validateCertFunc = func(rootCert, clientCert, clientKey string) error {
		return nil
	}
}

func resetValidateCertFilePaths() {
	validateCertFunc = validateCertFilePaths
}

func TestTLSManager_GetTLSSettings(t *testing.T) {
	logger := log.New()
	tlsManager := newTLSManager(logger)

	dsInfo := sqleng.DataSourceInfo{
		JsonData: sqleng.JsonData{
			Mode:                "require",
			ConfigurationMethod: "file-content",
		},
		DecryptedSecureJSONData: map[string]string{
			"tlsCACert":     "root-cert-content",
			"tlsClientCert": "client-cert-content",
			"tlsClientKey":  "client-key-content",
		},
	}

	tlsConfig, err := tlsManager.getTLSSettings(dsInfo)
	require.NoError(t, err)
	assert.Equal(t, "require", tlsConfig.Mode)
	assert.NotEmpty(t, tlsConfig.RootCertFile)
	assert.NotEmpty(t, tlsConfig.CertFile)
	assert.NotEmpty(t, tlsConfig.CertKeyFile)

	// Cleanup temporary files
	tlsManager.cleanupCertFiles(tlsConfig)
	assert.NoFileExists(t, tlsConfig.RootCertFile)
	assert.NoFileExists(t, tlsConfig.CertFile)
	assert.NoFileExists(t, tlsConfig.CertKeyFile)
}

func TestTLSManager_CleanupCertFiles_FilePath(t *testing.T) {
	logger := log.New()
	tlsManager := newTLSManager(logger)

	// Create temporary files for testing
	rootCertFile, err := tlsManager.writeCertFile("root-*.crt", "root-cert-content")
	require.NoError(t, err)
	clientCertFile, err := tlsManager.writeCertFile("client-*.crt", "client-cert-content")
	require.NoError(t, err)
	clientKeyFile, err := tlsManager.writeCertFile("client-*.key", "client-key-content")
	require.NoError(t, err)

	// Simulate a configuration where the method is "file-path"
	tlsConfig := tlsSettings{
		ConfigurationMethod: "file-path",
		RootCertFile:        rootCertFile,
		CertFile:            clientCertFile,
		CertKeyFile:         clientKeyFile,
	}

	// Call cleanupCertFiles
	tlsManager.cleanupCertFiles(tlsConfig)

	// Verify the files are NOT deleted
	assert.FileExists(t, rootCertFile, "Root certificate file should not be deleted")
	assert.FileExists(t, clientCertFile, "Client certificate file should not be deleted")
	assert.FileExists(t, clientKeyFile, "Client key file should not be deleted")

	// Cleanup the files manually
	err = os.Remove(rootCertFile)
	require.NoError(t, err)
	err = os.Remove(clientCertFile)
	require.NoError(t, err)
	err = os.Remove(clientKeyFile)
	require.NoError(t, err)
}

func TestTLSManager_CreateCertFiles(t *testing.T) {
	logger := log.New()
	tlsManager := newTLSManager(logger)

	dsInfo := sqleng.DataSourceInfo{
		DecryptedSecureJSONData: map[string]string{
			"tlsCACert":     "root-cert-content",
			"tlsClientCert": "client-cert-content",
			"tlsClientKey":  "client-key-content",
		},
	}

	tlsConfig := tlsSettings{
		ConfigurationMethod: "file-content",
	}
	err := tlsManager.createCertFiles(dsInfo, &tlsConfig)
	require.NoError(t, err)

	assert.FileExists(t, tlsConfig.RootCertFile)
	assert.FileExists(t, tlsConfig.CertFile)
	assert.FileExists(t, tlsConfig.CertKeyFile)

	// Cleanup temporary files
	tlsManager.cleanupCertFiles(tlsConfig)
	assert.NoFileExists(t, tlsConfig.RootCertFile)
	assert.NoFileExists(t, tlsConfig.CertFile)
	assert.NoFileExists(t, tlsConfig.CertKeyFile)
}

func TestTLSManager_WriteCertFile(t *testing.T) {
	logger := log.New()
	tlsManager := newTLSManager(logger)

	// Test writing a valid certificate file
	filePath, err := tlsManager.writeCertFile("test-*.crt", "test-cert-content")
	require.NoError(t, err)
	assert.FileExists(t, filePath)

	content, err := os.ReadFile(filepath.Clean(filePath))
	require.NoError(t, err)
	assert.Equal(t, "test-cert-content", string(content))

	// Cleanup the file
	err = os.Remove(filePath)
	require.NoError(t, err)
	assert.NoFileExists(t, filePath)
}

func TestTLSManager_CleanupCertFiles(t *testing.T) {
	logger := log.New()
	tlsManager := newTLSManager(logger)

	// Create temporary files for testing
	rootCertFile, err := tlsManager.writeCertFile("root-*.crt", "root-cert-content")
	require.NoError(t, err)
	clientCertFile, err := tlsManager.writeCertFile("client-*.crt", "client-cert-content")
	require.NoError(t, err)
	clientKeyFile, err := tlsManager.writeCertFile("client-*.key", "client-key-content")
	require.NoError(t, err)

	tlsConfig := tlsSettings{
		ConfigurationMethod: "file-content",
		RootCertFile:        rootCertFile,
		CertFile:            clientCertFile,
		CertKeyFile:         clientKeyFile,
	}

	// Cleanup the files
	tlsManager.cleanupCertFiles(tlsConfig)

	// Verify the files are deleted
	assert.NoFileExists(t, rootCertFile)
	assert.NoFileExists(t, clientCertFile)
	assert.NoFileExists(t, clientKeyFile)
}

func TestNewInstanceSettings_FileContentClientCertificate(t *testing.T) {
	certPEM, keyPEM := selfSignedPEM(t)
	addr := servePostgresRequiringClientCert(t)

	ctx := config.WithGrafanaConfig(t.Context(), config.NewGrafanaCfg(map[string]string{
		config.SQLMaxOpenConnsDefault:           "1",
		config.SQLMaxIdleConnsDefault:           "1",
		config.SQLMaxConnLifetimeSecondsDefault: "60",
		config.SQLRowLimit:                      "100",
		config.UserFacingDefaultError:           "error",
	}))
	settings := backend.DataSourceInstanceSettings{
		URL:      addr,
		User:     "grafana",
		JSONData: []byte(`{"database":"grafana","sslmode":"require","tlsConfigurationMethod":"file-content"}`),
		DecryptedSecureJSONData: map[string]string{
			"tlsClientCert": certPEM,
			"tlsClientKey":  keyPEM,
		},
	}

	instance, err := NewInstanceSettings(log.New())(ctx, settings)
	require.NoError(t, err)
	handler, ok := instance.(*sqleng.DataSourceHandler)
	require.True(t, ok)
	t.Cleanup(handler.Dispose)

	require.NoError(t, handler.Ping(ctx))
}

func TestPinClientCertificate(t *testing.T) {
	certPEM, keyPEM := selfSignedPEM(t)
	pair := map[string]string{"tlsClientCert": certPEM, "tlsClientKey": keyPEM}
	tests := []struct {
		name       string
		jsonData   sqleng.JsonData
		secure     map[string]string
		wantPinned bool
	}{
		{"file-content with prefer", sqleng.JsonData{Mode: "prefer", ConfigurationMethod: "file-content"}, pair, true},
		{"file-content with allow", sqleng.JsonData{Mode: "allow", ConfigurationMethod: "file-content"}, pair, true},
		{"file-content without a client pair", sqleng.JsonData{Mode: "require", ConfigurationMethod: "file-content"}, map[string]string{"tlsCACert": certPEM}, false},
		{"file-path", sqleng.JsonData{Mode: "require", ConfigurationMethod: "file-path"}, pair, false},
		{"disabled with a stale pair", sqleng.JsonData{Mode: "disable", ConfigurationMethod: "file-content"}, map[string]string{"tlsClientCert": "stale", "tlsClientKey": "stale"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			conf, err := pgconn.ParseConfig("host=localhost sslmode=" + tc.jsonData.Mode)
			require.NoError(t, err)

			err = pinClientCertificate(conf, sqleng.DataSourceInfo{JsonData: tc.jsonData, DecryptedSecureJSONData: tc.secure})
			require.NoError(t, err)

			configs := []*tls.Config{conf.TLSConfig}
			for _, fallback := range conf.Fallbacks {
				configs = append(configs, fallback.TLSConfig)
			}
			for _, c := range configs {
				if c != nil {
					assert.Equal(t, tc.wantPinned, len(c.Certificates) == 1)
				}
			}
		})
	}
}

func servePostgresRequiringClientCert(t *testing.T) string {
	t.Helper()
	certPEM, keyPEM := selfSignedPEM(t)
	serverCert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	require.NoError(t, err)
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{serverCert}, ClientAuth: tls.RequireAnyClientCert}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { servePostgresTLS(conn, tlsConfig) })
		}
	})
	return ln.Addr().String()
}

func servePostgresTLS(conn net.Conn, tlsConfig *tls.Config) {
	defer func() { _ = conn.Close() }()
	if _, err := pgproto3.NewBackend(conn, conn).ReceiveStartupMessage(); err != nil {
		return
	}
	if _, err := conn.Write([]byte("S")); err != nil {
		return
	}
	tlsConn := tls.Server(conn, tlsConfig)
	if err := tlsConn.Handshake(); err != nil {
		return
	}
	backend := pgproto3.NewBackend(tlsConn, tlsConn)
	if _, err := backend.ReceiveStartupMessage(); err != nil {
		return
	}
	backend.Send(&pgproto3.AuthenticationOk{})
	backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := backend.Flush(); err != nil {
		return
	}
	for {
		msg, err := backend.Receive()
		if err != nil {
			return
		}
		if _, ok := msg.(*pgproto3.Query); !ok {
			return
		}
		backend.Send(&pgproto3.EmptyQueryResponse{})
		backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if err := backend.Flush(); err != nil {
			return
		}
	}
}

func selfSignedPEM(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "grafana"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}
