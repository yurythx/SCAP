#!/usr/bin/env bash
# Testa scripts/instalacao.sh sem rede: o playbook, o ssh e o curl são
# trocados por dublês que registram as chamadas.
set -euo pipefail

aqui="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export SCAP_INSTALACOES="$tmp/inst"
log="$tmp/chamadas.log"
: >"$log"

cat >"$tmp/implantar" <<EOF
#!/usr/bin/env bash
echo "implantar \$* SEM_SEGREDOS_DO_REPO=\$SEM_SEGREDOS_DO_REPO" >>"$log"
[ "\${FALHA_IMPLANTAR:-}" != "\$2" ]
EOF
cat >"$tmp/ssh" <<EOF
#!/usr/bin/env bash
echo "ssh \${@: -2:1}" >>"$log"
EOF
cat >"$tmp/curl" <<EOF
#!/usr/bin/env bash
for a in "\$@"; do case "\$a" in https://*) echo "curl \$a" >>"$log";; esac; done
EOF
chmod +x "$tmp/implantar" "$tmp/ssh" "$tmp/curl"
export INSTALACAO_IMPLANTAR="$tmp/implantar" INSTALACAO_SSH="$tmp/ssh" INSTALACAO_CURL="$tmp/curl"
s="$aqui/instalacao.sh"

falha() { echo "FALHOU: $*" >&2; exit 1; }
espera_erro() { if "$@" >/dev/null 2>&1; then falha "deveria recusar: $*"; fi; }

# Criar: valida e grava inventário e group_vars.
espera_erro bash "$s" nova PM_X 10.0.0.1 pm.exemplo.gov.br
espera_erro bash "$s" nova pm_x 10.0.0 pm.exemplo.gov.br
espera_erro bash "$s" nova pm_x 10.0.0.1 "pm exemplo"
espera_erro bash "$s" nova pm_x
bash "$s" nova pm_a 10.0.0.1 pm-a.exemplo.gov.br >/dev/null
bash "$s" nova cm_b 10.0.0.2 cm-b.exemplo.gov.br >/dev/null
espera_erro bash "$s" nova pm_a 10.0.0.9 outro.gov.br
grep -q '^pm-a ansible_host=10.0.0.1$' "$SCAP_INSTALACOES/inventory.ini" || falha "host no inventário"
grep -q '^app_domain: pm-a.exemplo.gov.br$' "$SCAP_INSTALACOES/group_vars/pm_a/main.yml" || falha "domínio"
[ -f "$SCAP_INSTALACOES/group_vars/pm_a/segredos.yml" ] || falha "segredos.yml"

# Listar.
saida="$(bash "$s" listar)"
grep -q 'pm_a .*10.0.0.1 .*pm-a.exemplo.gov.br' <<<"$saida" || falha "listar: $saida"

# Atualizar: a de teste primeiro, backup antes, conferência depois.
sed -i 's/^instalacao_teste: false/instalacao_teste: true/' "$SCAP_INSTALACOES/group_vars/cm_b/main.yml"
espera_erro bash "$s" atualizar latest --todas
espera_erro bash "$s" atualizar sha-abc1234 nao_existe
bash "$s" atualizar sha-abc1234 --todas >/dev/null
esperado="ssh root@10.0.0.2
implantar --limit cm_b SEM_SEGREDOS_DO_REPO=1
curl https://cm-b.exemplo.gov.br/login
curl https://cm-b.exemplo.gov.br/api/public/v1/branding
ssh root@10.0.0.1
implantar --limit pm_a SEM_SEGREDOS_DO_REPO=1
curl https://pm-a.exemplo.gov.br/login
curl https://pm-a.exemplo.gov.br/api/public/v1/branding"
[ "$(cat "$log")" = "$esperado" ] || falha "ordem das chamadas:
$(cat "$log")"
grep -q '^app_image_tag: sha-abc1234$' "$SCAP_INSTALACOES/group_vars/pm_a/main.yml" || falha "versão gravada"

# Para na primeira falha: a seguinte fica na versão anterior.
: >"$log"
if FALHA_IMPLANTAR=cm_b bash "$s" atualizar sha-def5678 --todas >/dev/null 2>&1; then falha "deveria parar"; fi
grep -q 'pm_a' "$log" && falha "seguiu depois da falha"
grep -q '^app_image_tag: sha-abc1234$' "$SCAP_INSTALACOES/group_vars/pm_a/main.yml" || falha "pm_a mudou de versão"

echo "instalacao.sh: ok"
