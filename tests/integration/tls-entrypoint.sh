#!/bin/sh
set -eu

mkdir -p /tmp/tls
cp /certs/server.crt /certs/server.key /tmp/tls/
chown postgres:postgres /tmp/tls/server.crt /tmp/tls/server.key
chmod 0600 /tmp/tls/server.key

exec docker-entrypoint.sh postgres "$@"
