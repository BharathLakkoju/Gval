#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."

build() {
	if command -v kustomize >/dev/null 2>&1; then
		kustomize build "$1"
	else
		kubectl kustomize "$1"
	fi
}

need() {
	if ! printf '%s\n' "$1" | grep -q "$2"; then
		echo "missing $2 in $3" >&2
		exit 1
	fi
}

forbid() {
	if printf '%s\n' "$1" | grep -q "$2"; then
		echo "unexpected $2 in $3" >&2
		exit 1
	fi
}

for overlay in local prod; do
	path="deploy/k8s/overlays/$overlay"
	out=$(build "$path")
	need "$out" "kind: Service" "$path"
	need "$out" "type: ClusterIP" "$path"
	need "$out" "name: grpc" "$path"
	need "$out" "port: 9090" "$path"
	need "$out" "namespace: gval" "$path"
	need "$out" "kind: NetworkPolicy" "$path"
	if [ "$overlay" = prod ]; then
		need "$out" "kind: Ingress" "$path"
		need "$out" "secretName: gval-tls" "$path"
		need "$out" "gval.prod.internal" "$path"
		need "$out" "nginx.ingress.kubernetes.io/backend-protocol: GRPC" "$path"
	else
		forbid "$out" "kind: Ingress" "$path"
	fi
	echo "ok $path"
done
