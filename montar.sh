#!/usr/bin/env bash
# Monta o painel. Precisa de Go 1.27 e Node 22 ou mais novo.
#   bash montar.sh          só para este computador
#   bash montar.sh todos    os pacotes de Windows e Linux para baixar, em dist/, com a soma de cada um
set -euo pipefail
cd "$(dirname "$0")"
for x in node npm go; do
  command -v "$x" > /dev/null || { echo "Falta o $x. Instale Node 22 (nodejs.org) e Go 1.27 (go.dev/dl), abra outro terminal e tente de novo."; exit 1; }
done
versao="$(git describe --tags --always --dirty 2> /dev/null || echo dev)"; versao="${versao#v}"
(cd web && npm ci --ignore-scripts --no-audit --no-fund && npm run build)
um() {
  local nome="painel"
  [ "$1" = windows ] && nome="painel.exe"
  echo "  $1/$2"
  CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -buildvcs=false -ldflags="-s -w -X main.versao=$versao" -o "$3/$nome" .
}
if [ "${1:-}" != todos ]; then
  um "$(go env GOOS)" "$(go env GOARCH)" .
  echo "Pronto. Para experimentar com perguntas inventadas: ./painel exemplo"
  exit
fi
rm -rf dist/solto dist/aval-* dist/SOMAS.txt
for alvo in windows/amd64 linux/amd64 linux/arm64; do
  um "${alvo%/*}" "${alvo#*/}" "dist/solto/aval-$versao-${alvo/\//-}"
done
go run ./ferramentas/empacotar dist
