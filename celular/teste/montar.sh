#!/usr/bin/env bash
# Compila o código de rede do aplicativo sem Android, para testar no computador.
#   bash celular/teste/montar.sh SAIDA [pasta com os .java do aplicativo]
set -euo pipefail
aqui="$(cd "$(dirname "$0")" && pwd)"
fonte="${2:-$aqui/../android/src/io/github/flaviocesar/painel}"
rm -rf "$1"; mkdir -p "$1"
mapfile -t falsos < <(find "$aqui/falso" -name '*.java')
javac -encoding UTF-8 -nowarn -d "$1" "${falsos[@]}" "$fonte"/{Ligacao,Tunel,Avisos}.java
