#!/usr/bin/env bash
# Instalações dedicadas por contratante (ADR 094): cada prefeitura, câmara ou
# autarquia tem a sua VM, o seu banco e o seu domínio. O inventário delas
# fica FORA deste repositório público, em $SCAP_INSTALACOES (padrão
# ~/.config/scap/instalacoes; de preferência um repositório Git privado):
#
#   inventory.ini              grupos do Ansible, um por instalação
#   group_vars/<nome>/main.yml domínio, SSO e versão da instalação
#   group_vars/<nome>/segredos.yml  segredos (cifre com ansible-vault)
#
# Uso:
#   scripts/instalacao.sh nova <nome> <ip> <domínio>   cria a definição
#   scripts/instalacao.sh listar                       nome, host, domínio e versão
#   scripts/instalacao.sh implantar <nome>             roda o playbook nela
#   scripts/instalacao.sh atualizar <tag> <nome>...    backup, versão, playbook e
#                                                      conferência, uma por vez;
#                                                      para na primeira falha
#   scripts/instalacao.sh atualizar <tag> --todas      todas, a de teste primeiro
#                                                      (instalacao_teste: true)
#
# O nome é o do grupo no Ansible: minúsculas, dígitos e _ (pm_exemplo).
set -euo pipefail

raiz="$(cd "$(dirname "$0")/.." && pwd)"
dir="${SCAP_INSTALACOES:-$HOME/.config/scap/instalacoes}"
inventario="$dir/inventory.ini"
# Trocáveis nos testes.
implantar_cmd="${INSTALACAO_IMPLANTAR:-$raiz/scripts/infra-deploy.sh}"
ssh_cmd="${INSTALACAO_SSH:-ssh}"
curl_cmd="${INSTALACAO_CURL:-curl}"
chave="${NOVA_SSH_KEY:-$HOME/.ssh/id_ed25519_scap_deploy}"

erro() { echo "instalacao: $*" >&2; exit 1; }

nome_valido() { [[ "$1" =~ ^[a-z][a-z0-9_]{1,40}$ ]]; }

# valor <nome> <chave>: lê "chave: valor" do main.yml da instalação.
valor() {
  local arq="$dir/group_vars/$1/main.yml"
  [ -f "$arq" ] || return 0
  awk -v k="$2" -F': *' '$1 == k { v = $2; gsub(/^"|"$/, "", v); print v }' "$arq"
}

# host <nome>: o ansible_host da instalação no inventário.
host() {
  awk -v g="[$1]" '
    $0 == g { dentro = 1; next }
    /^\[/ { dentro = 0 }
    dentro && /ansible_host=/ { sub(/.*ansible_host=/, ""); sub(/[[:space:]].*/, ""); print; exit }
  ' "$inventario"
}

instalacoes() {
  [ -f "$inventario" ] || return 0
  sed -n 's/^\[\([a-z][a-z0-9_]*\)\]$/\1/p' "$inventario"
}

existe() { instalacoes | grep -qx "$1"; }

cmd_nova() {
  [ $# -eq 3 ] || erro "uso: nova <nome> <ip> <domínio>"
  local nome="$1" ip="$2" dominio="$3"
  nome_valido "$nome" || erro "nome inválido: $nome (minúsculas, dígitos e _, começando por letra)"
  [[ "$ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || erro "IP inválido: $ip"
  [[ "$dominio" =~ ^[a-z0-9]([a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}$ ]] || erro "domínio inválido: $dominio"
  mkdir -p "$dir/group_vars"
  existe "$nome" && erro "a instalação $nome já existe"
  {
    printf '\n[%s]\n%s ansible_host=%s\n' "$nome" "${nome//_/-}" "$ip"
    printf '\n[docker_hosts:children]\n%s\n\n[app_servers:children]\n%s\n' "$nome" "$nome"
  } >>"$inventario"
  mkdir -p "$dir/group_vars/$nome"
  cat >"$dir/group_vars/$nome/main.yml" <<EOF
---
# Instalação dedicada $nome (ADR 094). Nada aqui é compartilhado com outra.
app_domain: $dominio
app_api_host: api.$dominio
app_files_host: arquivos.$dominio
# Versão: a tag sha-<commit> de Actions > Release (scripts/instalacao.sh atualizar).
app_image_tag: ""
# A de teste recebe as versões antes das demais em "atualizar --todas".
instalacao_teste: false

# SSO do órgão: realm próprio ou o SSO dele.
keycloak_issuer_url: "https://sso.$dominio/realms/scap"
keycloak_realm: scap

# Conector da Cloudflare: o token do túnel em segredos.yml, ou o IP de um
# cloudflared na rede do órgão (só um dos dois). Sem Cloudflare, HTTPS local.
cloudflare_conector_ip: ""
cloudflare_tunnel_token: "{{ cloudflare_tunnel_token_instalacao | default('') }}"

backup_remote: ""
monitoring_enabled: true
EOF
  cat >"$dir/group_vars/$nome/segredos.yml" <<'EOF'
---
# Cifre antes de versionar: ansible-vault encrypt segredos.yml
keycloak_client_secret: ""
cloudflare_tunnel_token_instalacao: ""
EOF
  echo "Instalação $nome criada em $dir."
  echo "Próximos passos: preencha o SSO e os segredos, cifre segredos.yml e rode:"
  echo "  scripts/instalacao.sh implantar $nome"
}

cmd_listar() {
  local n
  printf '%-24s %-16s %-36s %s\n' NOME HOST DOMÍNIO VERSÃO
  while read -r n; do
    [ -n "$n" ] || continue
    printf '%-24s %-16s %-36s %s\n' "$n" "$(host "$n")" "$(valor "$n" app_domain)" "$(valor "$n" app_image_tag)"
  done < <(instalacoes)
}

# implantar <nome>: o playbook só nela, sem os segredos da instalação de
# referência deste repositório (são extra-vars e venceriam os dela).
cmd_implantar() {
  [ $# -eq 1 ] || erro "uso: implantar <nome>"
  existe "$1" || erro "instalação desconhecida: $1"
  SCAP_INSTALACOES="$dir" SEM_SEGREDOS_DO_REPO=1 "$implantar_cmd" --limit "$1"
}

# conferir <nome>: o site e a API respondem pelo domínio da instalação.
conferir() {
  local dominio url
  dominio="$(valor "$1" app_domain)"
  for url in "https://$dominio/login" "https://$dominio/api/public/v1/branding"; do
    "$curl_cmd" -fsS -o /dev/null --max-time 20 --retry 6 --retry-delay 10 --retry-all-errors "$url" ||
      { echo "instalacao: $1 não respondeu em $url" >&2; return 1; }
  done
}

atualizar_uma() {
  local nome="$1" tag="$2" arq="$dir/group_vars/$1/main.yml" h
  h="$(host "$nome")"
  [ -n "$h" ] || erro "sem ansible_host para $nome"
  echo "== $nome: backup"
  "$ssh_cmd" -i "$chave" -o BatchMode=yes "root@$h" \
    'cd /opt/scap && BACKUP_DIR=/root/backups/scap bash scripts/backup.sh' >/dev/null ||
    { echo "instalacao: o backup de $nome falhou; nada foi alterado" >&2; return 1; }
  echo "== $nome: $tag"
  sed -i.bak "s/^app_image_tag:.*/app_image_tag: $tag/" "$arq" && rm -f "$arq.bak"
  cmd_implantar "$nome" || { echo "instalacao: o playbook falhou em $nome" >&2; return 1; }
  conferir "$nome"
  echo "== $nome: ok"
}

cmd_atualizar() {
  [ $# -ge 2 ] || erro "uso: atualizar <tag> <nome>... | atualizar <tag> --todas"
  local tag="$1" alvo=() n
  shift
  [[ "$tag" =~ ^sha-[0-9a-f]{7,40}$ ]] || erro "tag inválida: $tag (sha-<commit> de Actions > Release)"
  if [ "$1" = --todas ]; then
    while read -r n; do [ "$(valor "$n" instalacao_teste)" = true ] && alvo+=("$n"); done < <(instalacoes)
    while read -r n; do [ "$(valor "$n" instalacao_teste)" = true ] || alvo+=("$n"); done < <(instalacoes)
  else
    alvo=("$@")
  fi
  [ ${#alvo[@]} -gt 0 ] || erro "nenhuma instalação em $inventario"
  for n in "${alvo[@]}"; do existe "$n" || erro "instalação desconhecida: $n"; done
  for n in "${alvo[@]}"; do
    atualizar_uma "$n" "$tag" || erro "parado em $n; as seguintes ficaram na versão anterior"
  done
  echo "Todas em $tag: ${alvo[*]}"
}

case "${1:-}" in
  nova) shift; cmd_nova "$@" ;;
  listar) cmd_listar ;;
  implantar) shift; cmd_implantar "$@" ;;
  atualizar) shift; cmd_atualizar "$@" ;;
  *) sed -n '2,21p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
