package postgresql

import (
	"context"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/grafana/grafana-plugin-sdk-go/config"
	"github.com/stretchr/testify/require"
)

func sharedTestConfig(extra map[string]string) map[string]string {
	m := map[string]string{
		config.SQLMaxOpenConnsDefault:           "10",
		config.SQLMaxIdleConnsDefault:           "10",
		config.SQLMaxConnLifetimeSecondsDefault: "60",
		config.SQLRowLimit:                      "100",
		config.UserFacingDefaultError:           "error",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func sharedTestSettings() backend.DataSourceInstanceSettings {
	return backend.DataSourceInstanceSettings{
		ID:                      1,
		UID:                     "pg",
		URL:                     "localhost:5432",
		User:                    "grafana",
		JSONData:                []byte(`{"database":"grafana","sslmode":"disable"}`),
		DecryptedSecureJSONData: map[string]string{"password": "test-only"},
		Updated:                 time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}
}

func newSharedTestInstance(t *testing.T, cfg map[string]string, settings backend.DataSourceInstanceSettings) *sharedInstance {
	t.Helper()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(sharedTestConfig(cfg)))
	inst, err := NewInstanceSettings(log.New())(ctx, settings)
	require.NoError(t, err)
	si, ok := inst.(*sharedInstance)
	require.True(t, ok)
	return si
}

func TestInstancesShareHandlerWhenUnusedConfigDiffers(t *testing.T) {
	// Two Grafana callers whose config differs only in a key the plugin doesn't read.
	a := newSharedTestInstance(t, map[string]string{"GF_LIVE_CLIENT_QUEUE_MAX_SIZE": "4194304"}, sharedTestSettings())
	b := newSharedTestInstance(t, map[string]string{"GF_LIVE_CLIENT_QUEUE_MAX_SIZE": "0"}, sharedTestSettings())
	require.Same(t, a.DataSourceHandler, b.DataSourceHandler)

	key := sharedKeyOf(t, a)
	require.Equal(t, 2, refsOf(key))

	// The SDK disposes the replaced instance. The handler stays for the other one.
	a.Dispose()
	a.Dispose() // a second Dispose must not drop another reference
	require.Equal(t, 1, refsOf(key))

	b.Dispose()
	require.Equal(t, 0, refsOf(key))

	// After the last Dispose, the next instance builds a new handler.
	c := newSharedTestInstance(t, nil, sharedTestSettings())
	t.Cleanup(c.Dispose)
	require.NotSame(t, a.DataSourceHandler, c.DataSourceHandler)
}

func TestInstancesDontShareHandlerWhenUsedInputsDiffer(t *testing.T) {
	base := newSharedTestInstance(t, nil, sharedTestSettings())
	t.Cleanup(base.Dispose)

	updated := sharedTestSettings()
	updated.Updated = updated.Updated.Add(time.Minute)
	otherSecret := sharedTestSettings()
	otherSecret.DecryptedSecureJSONData = map[string]string{"password": "other-test-only"}
	otherUID := sharedTestSettings()
	otherUID.UID = "pg-copy"

	for name, inst := range map[string]*sharedInstance{
		"settings updated":   newSharedTestInstance(t, nil, updated),
		"secret differs":     newSharedTestInstance(t, nil, otherSecret),
		"uid differs":        newSharedTestInstance(t, nil, otherUID),
		"row limit differs":  newSharedTestInstance(t, map[string]string{config.SQLRowLimit: "5"}, sharedTestSettings()),
		"error text differs": newSharedTestInstance(t, map[string]string{config.UserFacingDefaultError: "other"}, sharedTestSettings()),
	} {
		t.Cleanup(inst.Dispose)
		require.NotSame(t, base.DataSourceHandler, inst.DataSourceHandler, name)
	}
}

func TestHandlerKeyProxyFilePaths(t *testing.T) {
	settings := sharedTestSettings()
	sqlCfg := config.SQLConfig{RowLimit: 100}
	withValues := func(path string) *proxy.ClientCfg {
		return &proxy.ClientCfg{
			ClientCert: path + "/client.crt", ClientKey: path + "/client.key", RootCAs: []string{path + "/ca.crt"}, //nolint:staticcheck
			ClientCertVal: "cert", ClientKeyVal: "key", RootCAsVals: []string{"ca"},
			ProxyAddress: "proxy:443", ServerName: "proxy",
		}
	}
	key := func(c *proxy.ClientCfg) string {
		k, err := handlerKey(settings, sqlCfg, "error", c)
		require.NoError(t, err)
		return k
	}

	// The dialer uses the contents, so different file paths for the same contents share a pool.
	require.Equal(t, key(withValues("/a")), key(withValues("/b")))

	// Without contents the dialer reads the files, so the paths count.
	pathsOnly := func(path string) *proxy.ClientCfg {
		c := withValues(path)
		c.ClientCertVal, c.ClientKeyVal, c.RootCAsVals = "", "", nil
		return c
	}
	require.NotEqual(t, key(pathsOnly("/a")), key(pathsOnly("/b")))

	// A different client key means a different PDC network.
	otherKey := withValues("/a")
	otherKey.ClientKeyVal = "other-key"
	require.NotEqual(t, key(withValues("/a")), key(otherKey))
}

func sharedKeyOf(t *testing.T, si *sharedInstance) string {
	t.Helper()
	handlers.mu.Lock()
	defer handlers.mu.Unlock()
	for k, e := range handlers.entries {
		if e.handler == si.DataSourceHandler {
			return k
		}
	}
	t.Fatal("handler not in cache")
	return ""
}

func refsOf(key string) int {
	handlers.mu.Lock()
	defer handlers.mu.Unlock()
	if e, ok := handlers.entries[key]; ok {
		return e.refs
	}
	return 0
}
