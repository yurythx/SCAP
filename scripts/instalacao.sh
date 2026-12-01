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
#   scripts/instalacao.sh situacao [<nome>...]         painel da frota: versão,
#                                                      serviços, backups, disco;
#                                                      sai com 1 se algo pede atenção
#   scripts/instalacao.sh situacao --avisar <url> ...  o mesmo, e manda a tabela
#                                                      (POST de texto, ex.: ntfy)
#                                                      quando algo pede atenção
#   scripts/instalacao.sh ensaiar <nome>               restaura a cópia de fora
#                                                      mais recente (cifrada) e
#                                                      cronometra; não altera nada
#   scripts/instalacao.sh devolver <nome> <pasta> [--age <chave>]
#                                                      pacote com os dados do órgão
#                                                      no fim do contrato (banco,
#                                                      CSV, arquivos); com --age,
#                                                      cifrado para a chave dele
#
# O nome é o do grupo no Ansible: minúsculas, dígitos e _ (pm_exemplo).
# A chave privada age dos backups fica nesta máquina, nunca nas VMs:
# $SCAP_AGE_IDENTITY (padrão ~/.config/scap/age/chave.txt).
set -euo pipefail

raiz="$(cd "$(dirname "$0")/.." && pwd)"
dir="${SCAP_INSTALACOES:-$HOME/.config/scap/instalacoes}"
inventario="$dir/inventory.ini"
# Trocáveis nos testes.
implantar_cmd="${INSTALACAO_IMPLANTAR:-$raiz/scripts/infra-deploy.sh}"
ssh_cmd="${INSTALACAO_SSH:-ssh}"
curl_cmd="${INSTALACAO_CURL:-curl}"
age_cmd="${INSTALACAO_AGE:-age}"
identidade="${SCAP_AGE_IDENTITY:-$HOME/.config/scap/age/chave.txt}"
chave="${NOVA_SSH_KEY:-$HOME/.ssh/id_ed25519_scap_deploy}"

erro() { echo "instalacao: $*" >&2; exit 1; }

# remoto <host> <comando>: roda na VM, na pasta da aplicação.
remoto() { "$ssh_cmd" -i "$chave" -o BatchMode=yes "root@$1" "cd /opt/scap && $2"; }

nome_valido() { [[ "$1" =~ ^[a-z][a-z0-9_]{1,40}$ ]]; }

# valor <nome> <chave>: lê "chave: valor" do main.yml da instalação.
valor() {
  local arq="$dir/group_vars/$1/main.yml"
  [ -f "$arq" ] || return 0
  # Só o primeiro ": " separa: o valor pode ter ":" (fora:/scap/pm_x).
  awk -v k="$2" 'index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); sub(/ +#.*$/, "", v); gsub(/^"|"$/, "", v); print v }' "$arq"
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
# Só ela pode subir sem a cópia de fora do backup.
instalacao_teste: false

# Fuso do órgão (ADR 095): "hoje", prazos e datas legais.
app_fuso: America/Sao_Paulo

# SSO (ADR 096): o do órgão (client "scap" no realm dele) ou, para o órgão
# sem SSO, o Keycloak dentro desta instalação (sso_na_instalacao: true, em
# sso.$dominio; aí as keycloak_* abaixo são ignoradas).
sso_na_instalacao: false
keycloak_issuer_url: "https://sso.$dominio/realms/scap"
keycloak_realm: scap

# Conector da Cloudflare: o token do túnel em segredos.yml, ou o IP de um
# cloudflared na rede do órgão (só um dos dois). Sem Cloudflare, HTTPS local.
cloudflare_conector_ip: ""
cloudflare_tunnel_token: "{{ cloudflare_tunnel_token_instalacao | default('') }}"

# Cópia de fora do backup, cifrada com age: uma pasta SÓ desta instalação
# (ex.: "fora:/scap/$nome"); o destino com credencial vai em segredos.yml
# (backup_rclone_conf). A chave pública é a do operador (age-keygen -y).
backup_remote: ""
backup_age_recipient: ""
monitoring_enabled: true
EOF
  cat >"$dir/group_vars/$nome/segredos.yml" <<'EOF'
---
# Cifre antes de versionar: ansible-vault encrypt segredos.yml
keycloak_client_secret: ""
cloudflare_tunnel_token_instalacao: ""
# Conteúdo do rclone.conf do destino de backup_remote.
backup_rclone_conf: ""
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

# backup_fora_ok <nome>: instalação de órgão não sobe sem a cópia de fora,
# e cada uma tem a sua pasta (a retenção e o ensaio olham a pasta inteira).
backup_fora_ok() {
  local remoto_ n
  [ "$(valor "$1" instalacao_teste)" = true ] && return 0
  [ "${INSTALACAO_SEM_BACKUP_EXTERNO:-}" = 1 ] && return 0
  remoto_="$(valor "$1" backup_remote)"
  if [ -z "$remoto_" ]; then
    echo "instalacao: $1 sem backup_remote: os dados do órgão ficariam só no disco da VM." >&2
    echo "  Preencha backup_remote e backup_age_recipient em main.yml e backup_rclone_conf" >&2
    echo "  em segredos.yml (ou INSTALACAO_SEM_BACKUP_EXTERNO=1, ciente do risco)." >&2
    return 1
  fi
  while read -r n; do
    if [ "$n" != "$1" ] && [ "$(valor "$n" backup_remote)" = "$remoto_" ]; then
      echo "instalacao: $1 e $n usam o mesmo backup_remote ($remoto_)" >&2
      return 1
    fi
  done < <(instalacoes)
  return 0
}

# implantar <nome>: o playbook só nela, sem os segredos da instalação de
# referência deste repositório (são extra-vars e venceriam os dela).
cmd_implantar() {
  [ $# -eq 1 ] || erro "uso: implantar <nome>"
  existe "$1" || erro "instalação desconhecida: $1"
  backup_fora_ok "$1" || exit 1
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
  backup_fora_ok "$nome" || return 1
  echo "== $nome: backup"
  remoto "$h" 'BACKUP_DIR=/root/backups/scap bash scripts/backup.sh' >/dev/null ||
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

# situacao --avisar <url> [<nome>...]: o painel, e um POST de texto com a
# tabela para a url quando algo pede atenção. Num cron da máquina de quem
# opera, é o alerta da frota (docs/DEPLOY.md).
cmd_situacao_com_aviso() {
  local url="" saida rc=0
  if [ "${1:-}" = --avisar ]; then
    [ $# -ge 2 ] || erro "uso: situacao --avisar <url> [<nome>...]"
    url="$2"
    shift 2
    [[ "$url" =~ ^https://[^[:space:]]+$ ]] || erro "a url do aviso precisa ser https: $url"
  fi
  if [ -z "$url" ]; then
    cmd_situacao "$@"
    return
  fi
  saida="$(cmd_situacao "$@" 2>&1)" || rc=$?
  printf '%s
' "$saida"
  if [ "$rc" -ne 0 ]; then
    "$curl_cmd" -fsS -o /dev/null --max-time 20 -H "Title: SCAP: instalação pede atenção"       --data-binary "$saida" "$url" || echo "instalacao: o aviso para $url não saiu" >&2
  fi
  return "$rc"
}

# idade <epoch> <agora>: "3h", "2d" ou "nunca".
idade() {
  [[ "$1" =~ ^[0-9]+$ ]] || { echo nunca; return; }
  local s=$(($2 - $1))
  if [ "$s" -lt 172800 ]; then echo "$((s / 3600))h"; else echo "$((s / 86400))d"; fi
}

# recente <epoch> <agora> <limite>: o evento aconteceu e não está velho.
recente() { [[ "$1" =~ ^[0-9]+$ ]] && [ $(($2 - $1)) -le "$3" ]; }

# Limites do painel: backup diário, verificação semanal, ensaio mensal.
LIMITE_BACKUP=$((26 * 3600))
LIMITE_VERIFICACAO=$((8 * 86400))
LIMITE_ENSAIO=$((35 * 86400))
LIMITE_DISCO=85
LINHA='%-20s %-14s %-9s %-7s %-7s %-12s %-6s %s\n'

cmd_situacao() {
  local alvo=() n h saida agora atencao=0 problemas k v duracao
  local versao servicos backup verificacao ensaio fora disco
  if [ $# -gt 0 ]; then alvo=("$@"); else while read -r n; do alvo+=("$n"); done < <(instalacoes); fi
  [ ${#alvo[@]} -gt 0 ] || erro "nenhuma instalação em $inventario"
  for n in "${alvo[@]}"; do existe "$n" || erro "instalação desconhecida: $n"; done
  agora="${INSTALACAO_AGORA:-$(date +%s)}"
  # shellcheck disable=SC2059
  printf "$LINHA" NOME VERSÃO SERVIÇOS BACKUP VERIF ENSAIO DISCO ATENÇÃO
  for n in "${alvo[@]}"; do
    h="$(host "$n")"
    versao="" servicos="" backup="" verificacao="" ensaio="" fora="" disco="" problemas=""
    if ! saida="$(remoto "$h" 'bash scripts/situacao.sh' 2>/dev/null)"; then
      # shellcheck disable=SC2059
      printf "$LINHA" "$n" ? ? ? ? ? ? inacessível
      atencao=1
      continue
    fi
    while IFS='=' read -r k v; do
      case "$k" in
        versao) versao="$v" ;;
        servicos) servicos="$v" ;;
        backup) backup="$v" ;;
        verificacao) verificacao="$v" ;;
        ensaio) ensaio="$v" ;;
        fora) fora="$v" ;;
        disco) disco="$v" ;;
      esac
    done <<<"$saida"
    [ "$versao" = "$(valor "$n" app_image_tag)" ] || problemas+=" versão≠inventário"
    if [ -z "$servicos" ] || [ "${servicos%%/*}" != "${servicos#*/}" ] || [ "${servicos#*/}" = 0 ]; then
      problemas+=" serviços"
    fi
    recente "$backup" "$agora" $LIMITE_BACKUP || problemas+=" backup"
    recente "$verificacao" "$agora" $LIMITE_VERIFICACAO || problemas+=" verificação"
    if [ "$(valor "$n" instalacao_teste)" != true ]; then
      [ "$fora" = sim ] || problemas+=" sem-cópia-fora"
      recente "${ensaio%% *}" "$agora" $LIMITE_ENSAIO || problemas+=" ensaio"
    fi
    if ! [[ "$disco" =~ ^[0-9]+$ ]] || [ "$disco" -ge $LIMITE_DISCO ]; then problemas+=" disco"; fi
    duracao=""
    read -r _ duracao _ <<<"$ensaio"
    [[ "$duracao" =~ ^[0-9]+$ ]] && duracao=" ($((duracao / 60))min)" || duracao=""
    # shellcheck disable=SC2059
    printf "$LINHA" "$n" "${versao:-?}" "${servicos:-?}" "$(idade "$backup" "$agora")" \
      "$(idade "$verificacao" "$agora")" "$(idade "${ensaio%% *}" "$agora")$duracao" \
      "${disco:-?}%" "${problemas# }"
    [ -z "$problemas" ] || atencao=1
  done
  return $atencao
}

# ensaiar <nome>: baixa a cópia de fora mais recente (cifrada, pela própria
# VM), decifra AQUI com a chave privada e devolve o conteúdo à VM, que o
# restaura num banco temporário (restore.sh --verify). O conteúdo aberto só
# passa por canos (ssh), nunca por disco fora da VM. Grava hora e duração
# em .ultimo-ensaio, que o painel cobra todo mês.
cmd_ensaiar() {
  [ $# -eq 1 ] || erro "uso: ensaiar <nome>"
  existe "$1" || erro "instalação desconhecida: $1"
  local nome="$1" h fora_ arquivo inicio fim pasta=/root/ensaio-restauracao
  h="$(host "$nome")"
  fora_="$(valor "$nome" backup_remote)"
  [ -n "$fora_" ] || erro "$nome sem backup_remote: não há cópia de fora para ensaiar"
  [ -f "$identidade" ] || erro "sem a chave privada age em $identidade (SCAP_AGE_IDENTITY)"
  arquivo="$(remoto "$h" "rclone lsf --include 'projeto-nova-*.tar.age' $(printf %q "$fora_") | sort | tail -1")" ||
    erro "não consegui listar $fora_ a partir de $nome"
  [[ "$arquivo" =~ ^projeto-nova-[0-9-]+\.tar\.age$ ]] || erro "nenhuma cópia em $fora_"
  echo "== $nome: ensaio com $arquivo"
  inicio="$(date +%s)"
  remoto "$h" "rclone cat $(printf %q "$fora_/$arquivo")" |
    "$age_cmd" -d -i "$identidade" |
    remoto "$h" "rm -rf $pasta && mkdir -m 700 $pasta && tar -x -C $pasta" ||
    erro "falhou ao baixar, decifrar ou extrair $arquivo"
  remoto "$h" "d=\$(ls -d $pasta/2* | head -1) && bash scripts/restore.sh --verify \"\$d\"; rc=\$?; rm -rf $pasta; exit \$rc" ||
    erro "a restauração de teste de $nome falhou"
  fim="$(date +%s)"
  remoto "$h" "echo '$fim $((fim - inicio)) $arquivo' >/root/backups/scap/.ultimo-ensaio" ||
    erro "ensaio ok, mas não consegui registrá-lo em $nome"
  echo "== $nome: ensaio ok em $(((fim - inicio) / 60))min$(((fim - inicio) % 60))s"
}

# devolver <nome> <pasta> [--age <chave pública age do órgão>]: a VM monta
# o pacote (scripts/devolucao.sh) e o manda pelo ssh para <pasta>, nesta
# máquina. Com --age, o pacote chega cifrado para o órgão: só ele abre.
cmd_devolver() {
  [ $# -eq 2 ] || [ $# -eq 4 ] || erro "uso: devolver <nome> <pasta> [--age <chave pública age do órgão>]"
  local nome="$1" pasta="$2" destinatario="" h arq
  if [ $# -eq 4 ]; then
    [ "$3" = --age ] || erro "uso: devolver <nome> <pasta> [--age <chave pública age do órgão>]"
    destinatario="$4"
    [[ "$destinatario" =~ ^age1[a-z0-9]{50,}$ ]] || erro "chave age inválida: $destinatario"
  fi
  existe "$nome" || erro "instalação desconhecida: $nome"
  h="$(host "$nome")"
  mkdir -p "$pasta"
  arq="$pasta/devolucao-$nome-$(date +%Y%m%d-%H%M%S).tar"
  echo "== $nome: montando o pacote na VM (pode levar um tempo)"
  if [ -n "$destinatario" ]; then
    arq="$arq.age"
    remoto "$h" 'bash scripts/devolucao.sh' | "$age_cmd" -r "$destinatario" >"$arq" ||
      { rm -f "$arq"; erro "a devolução de $nome falhou; nada foi entregue"; }
  else
    remoto "$h" 'bash scripts/devolucao.sh' >"$arq" ||
      { rm -f "$arq"; erro "a devolução de $nome falhou; nada foi entregue"; }
  fi
  [ -s "$arq" ] || { rm -f "$arq"; erro "a devolução de $nome veio vazia"; }
  (cd "$(dirname "$arq")" && sha256sum "$(basename "$arq")" >"$(basename "$arq").sha256")
  echo "== $nome: $arq"
  echo "   hash em $arq.sha256; entregue os dois ao órgão"
}

case "${1:-}" in
  nova) shift; cmd_nova "$@" ;;
  listar) cmd_listar ;;
  implantar) shift; cmd_implantar "$@" ;;
  atualizar) shift; cmd_atualizar "$@" ;;
  situacao) shift; cmd_situacao_com_aviso "$@" ;;
  ensaiar) shift; cmd_ensaiar "$@" ;;
  devolver) shift; cmd_devolver "$@" ;;
  *) sed -n '2,37p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
