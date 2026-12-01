#!/usr/bin/env bash
# Situação desta instalação, uma "chave=valor" por linha, para o painel da
# frota (scripts/instalacao.sh situacao, que roda isto por ssh em cada VM):
#
#   versao=sha-...            imagem em uso (NOVA_IMAGE_TAG do .env)
#   servicos=<ok>/<total>     contêineres rodando e não unhealthy
#   backup=<epoch>            último backup que terminou
#   verificacao=<epoch>       última restauração de teste do backup local
#   ensaio=<epoch> <seg>      último ensaio da cópia de fora e a duração
#   fora=sim|nao              o cron envia a cópia cifrada para fora
#   disco=<pct>               uso do disco de /var/lib/docker
#
# Não altera nada.
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
BACKUP_DIR="${BACKUP_DIR:-/root/backups/scap}"

env_val() { grep "^$1=" .env 2>/dev/null | tail -1 | cut -d= -f2- || true; }
arq() { [ -f "$1" ] && head -1 "$1" || echo ""; }

echo "versao=$(env_val NOVA_IMAGE_TAG)"
total=0 ok=0
# Os de uma vez só (migrate, minio-init) que saíram com 0 não contam.
while read -r estado codigo saude; do
  [ -n "$estado" ] || continue
  [ "$estado" = exited ] && [ "$codigo" = 0 ] && continue
  total=$((total + 1))
  [ "$estado" = running ] && [ "${saude:-}" != unhealthy ] && ok=$((ok + 1))
done < <(docker compose ps -a --format '{{.State}} {{.ExitCode}} {{.Health}}' 2>/dev/null)
echo "servicos=$ok/$total"
echo "backup=$(arq "$BACKUP_DIR/.ultimo-ok")"
echo "verificacao=$(arq "$BACKUP_DIR/.ultima-verificacao-ok")"
echo "ensaio=$(arq "$BACKUP_DIR/.ultimo-ensaio")"
if grep -qs "BACKUP_REMOTE='[^']" /etc/cron.d/nova-backup; then echo "fora=sim"; else echo "fora=nao"; fi
d=/var/lib/docker; [ -d "$d" ] || d=/
echo "disco=$(df -P "$d" | awk 'NR == 2 { sub(/%/, "", $5); print $5 }')"
