# Changelog

## [14.1.1](https://github.com/grafana/grafana-postgresql-datasource/compare/v14.1.0...v14.1.1) (2026-12-24)


### 🐛 Bug Fixes

* **deps:** bump Go to 1.27.5 and plugin-ci-workflows to v13.0.2 ([#241](https://github.com/grafana/grafana-postgresql-datasource/issues/241)) ([4c90e90](https://github.com/grafana/grafana-postgresql-datasource/commit/4c90e905083f2a7c22343b6ff436dc1a1f53126e))
* return the connection error from a health check with no user ([#228](https://github.com/grafana/grafana-postgresql-datasource/issues/228)) ([0d4ad81](https://github.com/grafana/grafana-postgresql-datasource/commit/0d4ad813d64dc29be21dd2fce40d540b66a84b34))


### ✅ Tests

* fix the health check test build ([#240](https://github.com/grafana/grafana-postgresql-datasource/issues/240)) ([0999b0f](https://github.com/grafana/grafana-postgresql-datasource/commit/0999b0f552de039ff8d08daf4ce5ea630929942a))

## [14.1.0](https://github.com/grafana/grafana-postgresql-datasource/compare/v14.0.0...v14.1.0) (2026-12-08)


### 🎉 Features

* **timeseries:** add a cells metric and an opt-in long-to-wide cell limit ([#217](https://github.com/grafana/grafana-postgresql-datasource/issues/217)) ([9ee778a](https://github.com/grafana/grafana-postgresql-datasource/commit/9ee778ad7b6050b94710b5569d17e63dd361f5c6))


### 🐛 Bug Fixes

* **deps:** bump cross-spawn to 7.1.2 for CVE-2026-137199 ([#233](https://github.com/grafana/grafana-postgresql-datasource/issues/233)) ([873a808](https://github.com/grafana/grafana-postgresql-datasource/commit/873a808056fd77e7eb55d224c2c1ffde191cef12))
* **tls:** restore client certificate auth with the "Certificate content" method ([#231](https://github.com/grafana/grafana-postgresql-datasource/issues/231)) ([39fe0f9](https://github.com/grafana/grafana-postgresql-datasource/commit/39fe0f99f3ba8351a8468b78dfc8ae8e82ef029a))


### ♻️ Code Refactoring

* hold the connection pool in a sqlds pool manager ([#222](https://github.com/grafana/grafana-postgresql-datasource/issues/222)) ([f6ef551](https://github.com/grafana/grafana-postgresql-datasource/commit/f6ef551c306bad612f944c820f80b28810a87b7d))

## [14.0.0](https://github.com/grafana/grafana-postgresql-datasource/compare/v13.0.7...v14.0.0) (2026-12-02)


### ⚠ BREAKING CHANGES

* data sources that rely on ~/.pgpass or ~/.postgresql need forward_host_env_vars = grafana-postgresql-datasource. In the Grafana Docker image, the files must be in /usr/share/grafana.

### 🎉 Features

* **config:** add direct TLS/SSL negotiation for SNI-routing proxies ([#179](https://github.com/grafana/grafana-postgresql-datasource/issues/179)) ([0f5021b](https://github.com/grafana/grafana-postgresql-datasource/commit/0f5021bf3fb5e04ff58f20b218d9dbb6870fe0eb))
* stream query results and add a per-datasource response size limit ([#172](https://github.com/grafana/grafana-postgresql-datasource/issues/172)) ([6840391](https://github.com/grafana/grafana-postgresql-datasource/commit/6840391a01473d49bb882000362d098a28f4a6e6))


### 🐛 Bug Fixes

* **deps:** update backend dependencies ([#188](https://github.com/grafana/grafana-postgresql-datasource/issues/188)) ([a30b656](https://github.com/grafana/grafana-postgresql-datasource/commit/a30b656d484cbb957fe57a188e2e262bf4fb7cbb))
* **deps:** update frontend dependencies ([#198](https://github.com/grafana/grafana-postgresql-datasource/issues/198)) ([1966e22](https://github.com/grafana/grafana-postgresql-datasource/commit/1966e22798f684c74dbb66da90aed6220a450b06))
* **deps:** update frontend dependencies ([#209](https://github.com/grafana/grafana-postgresql-datasource/issues/209)) ([f2d827a](https://github.com/grafana/grafana-postgresql-datasource/commit/f2d827a099948cfadee58c70b73a24aceb7f39e8))
* **deps:** update module github.com/grafana/grafana-plugin-sdk-go to v0.299.0 ([#207](https://github.com/grafana/grafana-postgresql-datasource/issues/207)) ([27c93c2](https://github.com/grafana/grafana-postgresql-datasource/commit/27c93c28e2dc00953a7292e36099dae2eba61a6c))
* **deps:** update module github.com/grafana/grafana-plugin-sdk-go to v0.300.0 ([6a9becc](https://github.com/grafana/grafana-postgresql-datasource/commit/6a9beccff0443842b1de911019693c96d7ab14b7))
* **deps:** update module github.com/jackc/pgx/v5 to v5.13.0 ([#210](https://github.com/grafana/grafana-postgresql-datasource/issues/210)) ([a02d8f4](https://github.com/grafana/grafana-postgresql-datasource/commit/a02d8f4322f4cac21c078c669a6a1ab2d5322aa6))
* **security/medium/:** update dependency glob to v14 [security] ([#192](https://github.com/grafana/grafana-postgresql-datasource/issues/192)) ([4135565](https://github.com/grafana/grafana-postgresql-datasource/commit/4135565dd3f160286341a5287850e5dd16511371))
* treat max lifetime 0 as no limit ([#182](https://github.com/grafana/grafana-postgresql-datasource/issues/182)) ([bbddd05](https://github.com/grafana/grafana-postgresql-datasource/commit/bbddd05301ac65788a74c04e542d2c370094bbcc))


### 📝 Documentation

* **contributing:** correct the version bump of docs, test and ci commits ([#216](https://github.com/grafana/grafana-postgresql-datasource/issues/216)) ([0369c85](https://github.com/grafana/grafana-postgresql-datasource/commit/0369c853024ca68b58dba12bfec3e70794e4445d))


### ✅ Tests

* **e2e:** detect Grafana versions that serve the core PostgreSQL plugin ([#180](https://github.com/grafana/grafana-postgresql-datasource/issues/180)) ([c8de8e4](https://github.com/grafana/grafana-postgresql-datasource/commit/c8de8e4c3ad2584c87831e395b9b9e458a63fcfc))
* **e2e:** enable SQLite WAL and more transaction retries at startup ([#181](https://github.com/grafana/grafana-postgresql-datasource/issues/181)) ([d6bcff1](https://github.com/grafana/grafana-postgresql-datasource/commit/d6bcff156d102772fce9ca1f6dbaa8223eb90fdc))


### 🤖 Continuous Integration

* enrol in release-please and conventional commits ([#213](https://github.com/grafana/grafana-postgresql-datasource/issues/213)) ([9d081d8](https://github.com/grafana/grafana-postgresql-datasource/commit/9d081d83c6be477c4000574fc808e8876425b8ea))
* fix the nightly Cloud E2E workflow failing at startup ([#220](https://github.com/grafana/grafana-postgresql-datasource/issues/220)) ([6df694f](https://github.com/grafana/grafana-postgresql-datasource/commit/6df694fe23b047e1758ff2679b1ac6f14919f14d))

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
