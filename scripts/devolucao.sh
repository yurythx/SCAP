#!/usr/bin/env bash
# Devolução dos dados no fim do contrato (ADR 094): monta, nesta VM, o
# pacote com tudo o que é do órgão e o escreve no stdout como tar. O
# progresso vai para o stderr. scripts/instalacao.sh devolver <nome> o
# chama por ssh e grava o pacote na máquina de quem opera.
#
#   devolucao/
#     LEIA-ME.txt        o que é cada parte e como abrir
#     banco/scap.dump    o banco inteiro (pg_restore, PostgreSQL 16)
#     banco/sso.dump     o banco do SSO da instalação, se houver (ADR 096)
#     dados-abertos/     um CSV por tabela, com as linhas do órgão, e
#                        cliente.json (abre em qualquer planilha)
#     arquivos/          os documentos e anexos (todos os buckets)
#     SHA256SUMS         hashes de tudo acima
#
# Não vão: o .env e secrets/ (senhas e chaves desta instalação, não do
# órgão). Não altera nada na instalação.
set -euo pipefail

# Os comandos do docker compose leem o stdin: nenhum deles herda o do
# chamador (o ssh), que não é deles.
cd "$(dirname "$0")/.."
log() { printf '%s devolucao: %s\n' "$(date '+%F %T')" "$*" >&2; }

tmp="$(mktemp -d /root/devolucao.XXXXXX)"
trap 'rm -rf "$tmp"' EXIT
pkg="$tmp/devolucao"
mkdir -p "$pkg/banco" "$pkg/dados-abertos"

log "backup completo (banco, SSO e arquivos)"
# Num diretório próprio: não mexe na retenção nem nas métricas do backup
# diário, e nada sai para a cópia de fora.
BACKUP_DIR="$tmp/backup" BACKUP_REMOTE="" BACKUP_TEXTFILE_DIR="$tmp/sem-metricas" \
  bash scripts/backup.sh </dev/null >&2
src="$(find "$tmp/backup" -mindepth 1 -maxdepth 1 -type d -name '2*' | head -1)"
[ -n "$src" ] || { log "o backup não gerou a pasta"; exit 1; }
mv "$src/db.dump" "$pkg/banco/scap.dump"
[ -f "$src/keycloak-db.dump" ] && mv "$src/keycloak-db.dump" "$pkg/banco/sso.dump"
mv "$src/minio" "$pkg/arquivos"

log "dados abertos (um CSV por tabela)"
ids="$(docker compose run --rm --no-deps -T --entrypoint ./clientes migrate listar </dev/null | awk 'NR > 1 && $1 ~ /^[0-9a-f-]{36}$/ { print $1 }')"
if [ "$(printf '%s\n' "$ids" | grep -c .)" -ne 1 ]; then
  log "a instalação precisa ter exatamente um cliente (tem: $(printf '%s\n' "$ids" | grep -c .))"
  exit 1
fi
# A imagem roda sem root: a pasta aceita a escrita só durante a exportação.
chmod 0777 "$pkg/dados-abertos"
docker compose run --rm --no-deps -T -v "$pkg/dados-abertos:/out" --entrypoint ./clientes migrate \
  exportar -id "$ids" -dir /out </dev/null >&2
chmod 0755 "$pkg/dados-abertos"

cat >"$pkg/LEIA-ME.txt" <<EOF
Devolução dos dados — gerada em $(date '+%d/%m/%Y %H:%M') pelo SCAP.

banco/scap.dump
  O banco de dados inteiro, no formato do pg_restore (PostgreSQL 16).
  Restaurar: createdb scap && pg_restore --no-owner -d scap banco/scap.dump

banco/sso.dump (se existir)
  O banco do login (Keycloak) da instalação, com os usuários do órgão.

dados-abertos/
  Um arquivo CSV por tabela, com o cabeçalho das colunas, em UTF-8. Abre
  em qualquer planilha ou banco de dados. cliente.json identifica o órgão.

arquivos/
  Os documentos e anexos, numa pasta por bucket, com os nomes originais
  dos objetos.

SHA256SUMS
  Os hashes de cada arquivo. Conferir: sha256sum -c SHA256SUMS

Senhas e chaves da instalação não fazem parte da devolução.
EOF

(cd "$pkg" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum >SHA256SUMS)
log "pacote: $(du -sh "$pkg" | cut -f1), $(wc -l <"$pkg/SHA256SUMS") arquivos"
tar -C "$tmp" -cf - devolucao
