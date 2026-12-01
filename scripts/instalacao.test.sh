#!/usr/bin/env bash
# Testa scripts/instalacao.sh sem rede: o playbook, o ssh, o curl e o age
# são trocados por dublês que registram as chamadas.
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
# O ssh registra o host e o tipo do comando, e responde como a VM.
cat >"$tmp/ssh" <<EOF
#!/usr/bin/env bash
h="\${@: -2:1}"; c="\${@: -1}"
case "\$c" in
  *backup.sh*) echo "ssh \$h backup" >>"$log" ;;
  *situacao.sh*) echo "ssh \$h situacao" >>"$log"; cat "$tmp/situacao-\$h" ;;
  *"rclone lsf"*) echo "ssh \$h lsf \$c" >>"$log"; printf 'projeto-nova-20261130-023000.tar.age\n' ;;
  *"rclone cat"*) echo "ssh \$h cat" >>"$log"; printf 'CIFRADO' ;;
  *"tar -x"*) echo "ssh \$h extrai" >>"$log"; cat >"$tmp/extraido" ;;
  *restore.sh*) echo "ssh \$h verifica" >>"$log"; [ -z "\${FALHA_RESTORE:-}" ] ;;
  *ultimo-ensaio*) echo "ssh \$h registra" >>"$log" ;;
  *devolucao.sh*) echo "ssh \$h devolucao" >>"$log"; [ -z "\${FALHA_DEVOLUCAO:-}" ] || exit 1; printf 'TAR' ;;
  *) echo "ssh \$h ?? \$c" >>"$log"; exit 1 ;;
esac
EOF
cat >"$tmp/curl" <<EOF
#!/usr/bin/env bash
for a in "\$@"; do case "\$a" in https://*) echo "curl \$a" >>"$log";; esac; done
EOF
cat >"$tmp/age" <<EOF
#!/usr/bin/env bash
echo "age \$*" >>"$log"
printf 'ABERTO(%s)' "\$(cat)"
EOF
chmod +x "$tmp/implantar" "$tmp/ssh" "$tmp/curl" "$tmp/age"
export INSTALACAO_IMPLANTAR="$tmp/implantar" INSTALACAO_SSH="$tmp/ssh" INSTALACAO_CURL="$tmp/curl" INSTALACAO_AGE="$tmp/age"
export SCAP_AGE_IDENTITY="$tmp/chave.txt"
s="$aqui/instalacao.sh"

falha() { echo "FALHOU: $*" >&2; exit 1; }
espera_erro() { if "$@" >/dev/null 2>&1; then falha "deveria recusar: $*"; fi; }
gv() { echo "$SCAP_INSTALACOES/group_vars/$1/main.yml"; }

# Criar: valida e grava inventário e group_vars.
espera_erro bash "$s" nova PM_X 10.0.0.1 pm.exemplo.gov.br
espera_erro bash "$s" nova pm_x 10.0.0 pm.exemplo.gov.br
espera_erro bash "$s" nova pm_x 10.0.0.1 "pm exemplo"
espera_erro bash "$s" nova pm_x
bash "$s" nova pm_a 10.0.0.1 pm-a.exemplo.gov.br >/dev/null
bash "$s" nova cm_b 10.0.0.2 cm-b.exemplo.gov.br >/dev/null
espera_erro bash "$s" nova pm_a 10.0.0.9 outro.gov.br
grep -q '^pm-a ansible_host=10.0.0.1$' "$SCAP_INSTALACOES/inventory.ini" || falha "host no inventário"
grep -q '^app_domain: pm-a.exemplo.gov.br$' "$(gv pm_a)" || falha "domínio"
grep -q '^backup_remote: ""$' "$(gv pm_a)" || falha "backup_remote no modelo"
grep -q '^backup_rclone_conf: ""$' "$SCAP_INSTALACOES/group_vars/pm_a/segredos.yml" || falha "segredos.yml"

# Listar.
saida="$(bash "$s" listar)"
grep -q 'pm_a .*10.0.0.1 .*pm-a.exemplo.gov.br' <<<"$saida" || falha "listar: $saida"

# Instalação de órgão não sobe sem a cópia de fora, nem dividindo a pasta.
sed -i 's/^instalacao_teste: false/instalacao_teste: true/' "$(gv cm_b)"
espera_erro bash "$s" implantar pm_a
INSTALACAO_SEM_BACKUP_EXTERNO=1 bash "$s" implantar pm_a >/dev/null || falha "aceite explícito do risco"
sed -i 's|^backup_remote: ""|backup_remote: "fora:/scap/pm_a"|' "$(gv pm_a)" "$(gv cm_b)"
espera_erro bash "$s" implantar pm_a
sed -i 's|^backup_remote: .*|backup_remote: ""|' "$(gv cm_b)"
bash "$s" implantar cm_b >/dev/null || falha "a de teste dispensa a cópia de fora"
bash "$s" implantar pm_a >/dev/null || falha "implantar com cópia de fora"

# Atualizar: a de teste primeiro, backup antes, conferência depois.
: >"$log"
espera_erro bash "$s" atualizar latest --todas
espera_erro bash "$s" atualizar sha-abc1234 nao_existe
bash "$s" atualizar sha-abc1234 --todas >/dev/null
esperado="ssh root@10.0.0.2 backup
implantar --limit cm_b SEM_SEGREDOS_DO_REPO=1
curl https://cm-b.exemplo.gov.br/login
curl https://cm-b.exemplo.gov.br/api/public/v1/branding
ssh root@10.0.0.1 backup
implantar --limit pm_a SEM_SEGREDOS_DO_REPO=1
curl https://pm-a.exemplo.gov.br/login
curl https://pm-a.exemplo.gov.br/api/public/v1/branding"
[ "$(cat "$log")" = "$esperado" ] || falha "ordem das chamadas:
$(cat "$log")"
grep -q '^app_image_tag: sha-abc1234$' "$(gv pm_a)" || falha "versão gravada"

# Para na primeira falha: a seguinte fica na versão anterior.
: >"$log"
if FALHA_IMPLANTAR=cm_b bash "$s" atualizar sha-def5678 --todas >/dev/null 2>&1; then falha "deveria parar"; fi
grep -q 'pm_a' "$log" && falha "seguiu depois da falha"
grep -q '^app_image_tag: sha-abc1234$' "$(gv pm_a)" || falha "pm_a mudou de versão"
sed -i 's/^app_image_tag: .*/app_image_tag: sha-abc1234/' "$(gv cm_b)"

# Situação: tudo em dia sai com 0; cada pendência aparece e sai com 1.
agora=2000000000
export INSTALACAO_AGORA=$agora
situacao_vm() { # host versao servicos backup verificacao ensaio fora disco
  printf 'versao=%s\nservicos=%s\nbackup=%s\nverificacao=%s\nensaio=%s\nfora=%s\ndisco=%s\n' \
    "${@:2}" >"$tmp/situacao-root@$1"
}
situacao_vm 10.0.0.1 sha-abc1234 9/9 $((agora - 3600)) $((agora - 86400)) "$((agora - 864000)) 754 x" sim 40
situacao_vm 10.0.0.2 sha-abc1234 9/9 $((agora - 7200)) $((agora - 86400)) "" nao 40
saida="$(bash "$s" situacao)" || falha "situação em dia deveria sair com 0:
$saida"
grep -q '^pm_a .*sha-abc1234 .*9/9 .*1h .*24h .*10d (12min) .*40% *$' <<<"$saida" || falha "linha de pm_a:
$saida"
grep -q '^cm_b .*nunca .*40% *$' <<<"$saida" || falha "a de teste dispensa a cópia de fora e o ensaio:
$saida"

situacao_vm 10.0.0.1 sha-0000000 8/9 $((agora - 200000)) "" "" nao 91
if saida="$(bash "$s" situacao pm_a)"; then falha "pendências deveriam sair com 1"; fi
for p in versão≠inventário serviços backup verificação sem-cópia-fora ensaio disco; do
  grep -q " $p\( \|$\)" <<<"$saida" || falha "faltou '$p':
$saida"
done
rm "$tmp/situacao-root@10.0.0.2"
if saida="$(bash "$s" situacao cm_b)"; then falha "VM inacessível deveria sair com 1"; fi
grep -q 'inacessível' <<<"$saida" || falha "inacessível: $saida"
espera_erro bash "$s" situacao nao_existe

# Aviso da frota: só quando algo pede atenção, e só para https.
situacao_vm 10.0.0.1 sha-abc1234 9/9 $((agora - 3600)) $((agora - 86400)) "$((agora - 864000)) 754 x" sim 40
: >"$log"
bash "$s" situacao --avisar https://ntfy.exemplo/scap pm_a >/dev/null || falha "em dia, com aviso"
grep -q "curl" "$log" && falha "avisou sem pendência"
situacao_vm 10.0.0.1 sha-abc1234 9/9 $((agora - 3600)) $((agora - 86400)) "$((agora - 864000)) 754 x" sim 95
if bash "$s" situacao --avisar https://ntfy.exemplo/scap pm_a >/dev/null; then falha "disco cheio deveria sair com 1"; fi
grep -q "curl https://ntfy.exemplo/scap" "$log" || falha "não avisou: $(cat "$log")"
espera_erro bash "$s" situacao --avisar http://sem-tls pm_a
espera_erro bash "$s" situacao --avisar

# Ensaio: a VM baixa o cifrado, a chave daqui decifra, a VM extrai e
# restaura no banco temporário; nada é registrado se falhar.
espera_erro bash "$s" ensaiar cm_b        # sem cópia de fora
espera_erro bash "$s" ensaiar pm_a        # sem a chave privada
: >"$SCAP_AGE_IDENTITY"
: >"$log"
bash "$s" ensaiar pm_a >/dev/null || falha "ensaio"
esperado="ssh root@10.0.0.1 lsf cd /opt/scap && rclone lsf --include 'projeto-nova-*.tar.age' fora:/scap/pm_a | sort | tail -1
ssh root@10.0.0.1 cat
age -d -i $SCAP_AGE_IDENTITY
ssh root@10.0.0.1 extrai
ssh root@10.0.0.1 verifica
ssh root@10.0.0.1 registra"
[ "$(sort "$log")" = "$(sort <<<"$esperado")" ] || falha "chamadas do ensaio:
$(cat "$log")"
[ "$(cat "$tmp/extraido")" = "ABERTO(CIFRADO)" ] || falha "o que chegou à VM: $(cat "$tmp/extraido")"
: >"$log"
if FALHA_RESTORE=1 bash "$s" ensaiar pm_a >/dev/null 2>&1; then falha "ensaio com restauração falha"; fi
grep -q registra "$log" && falha "registrou ensaio que falhou"

# Devolução: o pacote vem da VM para a pasta daqui, com o hash; com
# --age, cifrado para a chave do órgão; falhando, nada fica entregue.
chave_orgao="age1$(printf 'q%.0s' $(seq 1 58))"
espera_erro bash "$s" devolver pm_a                        # sem pasta
espera_erro bash "$s" devolver nao_existe "$tmp/dev"
espera_erro bash "$s" devolver pm_a "$tmp/dev" --age xyz
espera_erro bash "$s" devolver pm_a "$tmp/dev" --chave "$chave_orgao"
bash "$s" devolver pm_a "$tmp/dev" >/dev/null || falha "devolver"
pacote="$(ls "$tmp"/dev/devolucao-pm_a-*.tar)"
[ "$(cat "$pacote")" = TAR ] || falha "conteúdo do pacote: $(cat "$pacote")"
(cd "$tmp/dev" && sha256sum -c --quiet "$(basename "$pacote").sha256") || falha "hash do pacote"
rm -rf "${tmp:?}/dev"
bash "$s" devolver pm_a "$tmp/dev" --age "$chave_orgao" >/dev/null || falha "devolver cifrado"
[ "$(cat "$tmp"/dev/devolucao-pm_a-*.tar.age)" = "ABERTO(TAR)" ] || falha "pacote cifrado pelo age"
rm -rf "${tmp:?}/dev"
if FALHA_DEVOLUCAO=1 bash "$s" devolver pm_a "$tmp/dev" >/dev/null 2>&1; then falha "devolução que falhou"; fi
[ -z "$(ls -A "$tmp/dev" 2>/dev/null)" ] || falha "sobrou pacote da devolução que falhou: $(ls "$tmp/dev")"

echo "instalacao.sh: ok"
