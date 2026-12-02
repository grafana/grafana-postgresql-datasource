# Changelog

## 13.0.7

- Update backend dependencies
- Fix a connection freeze between Grafana and the plugin under heavy query load by updating google.golang.org/grpc to v1.85.0 ([grpc/grpc-go#9330](https://github.com/grpc/grpc-go/issues/9330))

## 13.0.6

- **Breaking:** pgx v5.11.0 ([#176](https://github.com/grafana/grafana-postgresql-datasource/pull/176)) reads `~/.pgpass` and the `~/.postgresql/` certificates through `$HOME`. The data source finds these files only when `forward_host_env_vars` includes `grafana-postgresql-datasource`. In the Grafana Docker image, these files must be in `/usr/share/grafana`.
- Fix security vulnerabilities in frontend and Go dependencies ([#178](https://github.com/grafana/grafana-postgresql-datasource/pull/178))
- Update Go to 1.27.3 ([#183](https://github.com/grafana/grafana-postgresql-datasource/pull/183))
- Pin golangci-lint to 2.15.0 across CI and release workflows ([#184](https://github.com/grafana/grafana-postgresql-datasource/pull/184))

## 13.0.5

- Fix security vulnerabilities (CVE-2026-102276, CVE-2026-102278, CVE-2026-102990)

## 13.0.4

- Fix security vulnerabilities (CVE-2026-84445)

## 13.0.3

- Clear CVEs due in the current SLO window across frontend dependencies ([#169](https://github.com/grafana/grafana-postgresql-datasource/pull/169))
- Add secure socks proxy (PDC) end to end coverage ([#159](https://github.com/grafana/grafana-postgresql-datasource/pull/159))
- Fixes CVE-2026-19475 ([#168](https://github.com/grafana/grafana-postgresql-datasource/pull/168))

## 13.0.2

- Bump go v1.26.7 and grafana-plugin-sdk-go v0.296.4 ([#119](https://github.com/grafana/grafana-postgresql-datasource/pull/119))
- Bump frontend dependencies ([#110](https://github.com/grafana/grafana-postgresql-datasource/pull/110))
- Bump grafana/* dependencies ([#154](https://github.com/grafana/grafana-postgresql-datasource/pull/154))
- Preserve SQLCommenter tags in stripSQLComments ([#156](https://github.com/grafana/grafana-postgresql-datasource/pull/156))
- feat(config): add PostgreSQL versions 16, 17, and 18 to version dropdown ([#156](https://github.com/grafana/grafana-postgresql-datasource/pull/157))

## 13.0.1

- Bump and pin frontend dependencies
- Fix data source init failure when maxOpenConns=0 ([#103](https://github.com/grafana/grafana-postgresql-datasource/pull/103))

## 13.0.0

- Initial public release as external plugin.
- Allow sql_engine to return results for EXPLAIN queries ([#23](https://github.com/grafana/grafana-postgresql-datasource/pull/23))

## 1.0.0 (Unreleased)

- Initial release.
