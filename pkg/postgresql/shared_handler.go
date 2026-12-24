package postgresql

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/grafana/grafana-postgresql-datasource/pkg/postgresql/sqleng"
)

// The SDK builds a new instance whenever any Grafana config key in a request differs from
// the cached instance's config. When two Grafana callers query the same data source, for
// example a stack's own Grafana and a shared query service, their config can differ in keys
// this plugin never reads. Each switch between the callers would then open a new connection
// pool and close the old one, cancelling connections that are still being set up.
//
// handlerCache hands out one handler, and so one pool, per set of factory inputs. An
// instance built from the same inputs gets the same handler. The handler is disposed when
// the last instance using it is disposed.
type handlerCache struct {
	mu      sync.Mutex
	entries map[string]*sharedHandler
}

type sharedHandler struct {
	handler *sqleng.DataSourceHandler
	refs    int
}

var handlers = &handlerCache{entries: map[string]*sharedHandler{}}

// sharedInstance is what the SDK caches. It serves requests with the shared handler, but its
// Dispose only drops its reference to it.
type sharedInstance struct {
	*sqleng.DataSourceHandler
	release func()
}

func (i *sharedInstance) Dispose() {
	i.release()
}

// get returns an instance for key, building the handler with build if no live instance
// uses that key.
func (c *handlerCache) get(key string, build func() (*sqleng.DataSourceHandler, error)) (*sharedInstance, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	e, ok := c.entries[key]
	if !ok {
		h, err := build()
		if err != nil {
			return nil, err
		}
		e = &sharedHandler{handler: h}
		c.entries[key] = e
	}
	e.refs++

	var once sync.Once
	return &sharedInstance{
		DataSourceHandler: e.handler,
		release:           func() { once.Do(func() { c.release(key, e) }) },
	}, nil
}

func (c *handlerCache) release(key string, e *sharedHandler) {
	c.mu.Lock()
	e.refs--
	last := e.refs == 0
	if last {
		delete(c.entries, key)
	}
	c.mu.Unlock()

	if last {
		e.handler.Dispose()
	}
}

// handlerKey hashes everything the factory builds a handler from: all data source settings,
// including secrets, and the Grafana config values the plugin reads. Two instances with the
// same key would build the same pool, so they can share one.
func handlerKey(settings backend.DataSourceInstanceSettings, sqlCfg config.SQLConfig, userFacingDefaultError string, proxyCfg *proxy.ClientCfg) (string, error) {
	b, err := json.Marshal(struct {
		Settings               backend.DataSourceInstanceSettings
		Secure                 map[string]string
		SQL                    config.SQLConfig
		UserFacingDefaultError string
		Proxy                  *proxy.ClientCfg
	}{
		Settings:               settings,
		Secure:                 settings.DecryptedSecureJSONData,
		SQL:                    sqlCfg,
		UserFacingDefaultError: userFacingDefaultError,
		Proxy:                  proxyKey(proxyCfg),
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// proxyKey drops the PDC file paths when the dialer uses the certificate contents instead.
// The paths can differ between Grafana callers that send the same certificates.
func proxyKey(cfg *proxy.ClientCfg) *proxy.ClientCfg {
	if cfg == nil || len(cfg.RootCAsVals) == 0 {
		return cfg
	}
	c := *cfg
	c.ClientCert, c.ClientKey, c.RootCAs = "", "", nil //nolint:staticcheck
	return &c
}
