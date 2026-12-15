#!/bin/sh
set -eu

out=/certs
if [ -f "$out/ca.crt" ] && [ -f "$out/server.crt" ] && [ -f "$out/server.key" ] && [ -f "$out/other-ca.crt" ] &&
	[ -f "$out/client.crt" ] && [ -f "$out/client.key" ]; then
	exit 0
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

new_ca() {
	openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=$2" \
		-addext basicConstraints=critical,CA:TRUE \
		-addext keyUsage=critical,keyCertSign,cRLSign \
		-keyout "$work/$1.key" -out "$work/$1.crt"
}

new_ca ca grafana-integration-ca
new_ca other-ca grafana-integration-other-ca

new_cert() {
	name=$1
	cn=$2
	shift 2
	openssl req -newkey rsa:2048 -nodes -subj "/CN=$cn" \
		-keyout "$work/$name.key" -out "$work/$name.csr"
	printf '%s\n' basicConstraints=CA:FALSE keyUsage=critical,digitalSignature,keyEncipherment "$@" >"$work/$name.ext"
	openssl x509 -req -in "$work/$name.csr" -CA "$work/ca.crt" -CAkey "$work/ca.key" \
		-CAcreateserial -days 3650 -extfile "$work/$name.ext" -out "$work/$name.crt"
}

new_cert server localhost extendedKeyUsage=serverAuth subjectAltName=DNS:localhost,IP:127.0.0.1
new_cert client cert_auth extendedKeyUsage=clientAuth

owner=$(stat -c %u:%g "$out")
for f in ca.crt other-ca.crt server.crt server.key client.crt client.key; do
	cp "$work/$f" "$out/$f"
	chown "$owner" "$out/$f"
	chmod 0644 "$out/$f"
done
chmod 0600 "$out/server.key" "$out/client.key"
