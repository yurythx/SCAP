"use client";

import { Building2, Pencil, Plus, Trash2, UserRound } from "lucide-react";
import { useState, type FormEvent } from "react";

import { ChefiasPanel, type PosicaoChefia } from "@/components/iam/ChefiasPanel";
import { ConfirmButton } from "@/components/plataforma/ConfirmButton";
import { DataState } from "@/components/plataforma/DataState";
import { useAction } from "@/components/plataforma/useAction";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { Dialog } from "@/components/ui/Dialog";
import { Input } from "@/components/ui/Input";
import { Select } from "@/components/ui/Select";
import { apiClient } from "@/lib/api/client";
import { useApiQuery } from "@/lib/api/swr";
import { usePlataforma } from "@/lib/plataforma/PlataformaProvider";
import { departamentosGeridos, hasPermission, unidadesGeridas } from "@/lib/plataforma/permissions";
import type {
  Departamento,
  Entidade,
  OrgTree,
  Pessoa,
  RegimeEntidade,
  Unidade,
} from "@/lib/plataforma/types";

const REGIME_LABEL: Record<RegimeEntidade, string> = {
  administracao_direta: "Administração direta",
  autarquia_fundacao: "Autarquia / fundação",
  empresa_estatal: "Empresa estatal",
  organizacao_privada: "Organização privada",
};

const REGIME_OPTIONS: { value: RegimeEntidade; label: string }[] = [
  { value: "administracao_direta", label: REGIME_LABEL.administracao_direta },
  { value: "autarquia_fundacao", label: REGIME_LABEL.autarquia_fundacao },
  { value: "empresa_estatal", label: REGIME_LABEL.empresa_estatal },
  { value: "organizacao_privada", label: REGIME_LABEL.organizacao_privada },
];

const REGIME_TRIBUTARIO_OPTIONS = [
  { value: "", label: "Não se aplica" },
  { value: "1", label: "Simples Nacional" },
  { value: "2", label: "Simples Nacional (excesso de sublimite)" },
  { value: "3", label: "Regime normal" },
  { value: "4", label: "MEI" },
];

/** Campos de texto institucionais enviados como digitados (a API normaliza). */
const CAMPOS_INSTITUCIONAIS = [
  "razao_social",
  "nome_fantasia",
  "natureza_juridica",
  "inscricao_estadual",
  "inscricao_municipal",
  "cnae_principal",
  "regime_tributario",
  "registro_junta",
  "cep",
  "logradouro",
  "numero",
  "complemento",
  "bairro",
  "municipio_ibge",
  "municipio_nome",
  "uf",
  "telefone",
  "email",
  "site",
  "responsavel_cargo",
  "contador_crc",
] as const;

/** Formata um CNPJ de 14 dígitos para exibição. */
function formatarCNPJ(doc: string) {
  return /^\d{14}$/.test(doc)
    ? doc.replace(/^(\d{2})(\d{3})(\d{3})(\d{4})(\d{2})$/, "$1.$2.$3/$4-$5")
    : doc;
}

function DadosInstitucionais({ r, id }: { r: Partial<Entidade>; id: (f: string) => string }) {
  const { data: pessoas } = useApiQuery<Pessoa[]>("v1/pessoas");
  // A pessoa já gravada entra sempre nas opções: sem acesso ao cadastro de
  // pessoas (403) ou antes de a lista chegar, salvar não pode apagá-la.
  const opcoesPessoa = (atual?: string | null) => {
    const lista = (pessoas ?? []).map((p) => ({ value: p.id, label: p.nome }));
    if (atual && !lista.some((o) => o.value === atual))
      lista.unshift({ value: atual, label: "Pessoa já vinculada" });
    return [{ value: "", label: "Não informado" }, ...lista];
  };
  const campo = (
    f: (typeof CAMPOS_INSTITUCIONAIS)[number],
    label: string,
    extra: { maxLength?: number; placeholder?: string; type?: string } = {},
  ) => (
    <Input
      id={id(f)}
      name={f}
      label={label}
      maxLength={extra.maxLength ?? 300}
      placeholder={extra.placeholder}
      type={extra.type}
      defaultValue={r[f] ?? ""}
    />
  );
  return (
    <fieldset className="flex flex-col gap-3 rounded-md border border-border p-3">
      <legend className="px-1 text-sm font-medium">Dados institucionais</legend>
      {campo("razao_social", "Razão social")}
      <div className="grid gap-3 sm:grid-cols-2">
        {campo("nome_fantasia", "Nome fantasia")}
        {campo("natureza_juridica", "Natureza jurídica", { placeholder: "ex.: 201-1" })}
        {campo("cnae_principal", "CNAE principal", { placeholder: "ex.: 8411-6/00" })}
        <Select
          id={id("regime_tributario")}
          name="regime_tributario"
          label="Regime tributário (CRT)"
          options={REGIME_TRIBUTARIO_OPTIONS}
          defaultValue={r.regime_tributario ?? ""}
        />
        {campo("inscricao_estadual", "Inscrição estadual")}
        {campo("inscricao_municipal", "Inscrição municipal")}
        <Input
          id={id("data_inicio_atividade")}
          name="data_inicio_atividade"
          type="date"
          label="Início da atividade"
          defaultValue={r.data_inicio_atividade ?? ""}
        />
        {campo("registro_junta", "Registro na Junta (NIRE)")}
      </div>
      <p className="text-xs font-medium text-muted">Sede</p>
      <div className="grid gap-3 sm:grid-cols-3">
        {campo("cep", "CEP", { placeholder: "00000-000" })}
        <div className="sm:col-span-2">{campo("logradouro", "Logradouro")}</div>
        {campo("numero", "Número")}
        {campo("complemento", "Complemento")}
        {campo("bairro", "Bairro")}
        {campo("municipio_nome", "Município")}
        {campo("municipio_ibge", "Código IBGE do município", { placeholder: "7 dígitos" })}
        {campo("uf", "UF", { maxLength: 2 })}
      </div>
      <p className="text-xs font-medium text-muted">Contato</p>
      <div className="grid gap-3 sm:grid-cols-3">
        {campo("telefone", "Telefone")}
        {campo("email", "E-mail", { type: "email" })}
        {campo("site", "Site")}
      </div>
      <p className="text-xs font-medium text-muted">Responsáveis</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <Select
          // Remonta quando a lista chega: o valor padrão de um select não
          // controlado só vale se a opção já existir na montagem.
          key={`responsavel_pessoa_id-${pessoas ? "ok" : "carregando"}`}
          id={id("responsavel_pessoa_id")}
          name="responsavel_pessoa_id"
          label="Responsável legal"
          options={opcoesPessoa(r.responsavel_pessoa_id)}
          defaultValue={r.responsavel_pessoa_id ?? ""}
        />
        {campo("responsavel_cargo", "Cargo do responsável")}
        <Select
          // Remonta quando a lista chega: o valor padrão de um select não
          // controlado só vale se a opção já existir na montagem.
          key={`contador_pessoa_id-${pessoas ? "ok" : "carregando"}`}
          id={id("contador_pessoa_id")}
          name="contador_pessoa_id"
          label="Contador"
          options={opcoesPessoa(r.contador_pessoa_id)}
          defaultValue={r.contador_pessoa_id ?? ""}
        />
        {campo("contador_crc", "CRC do contador")}
      </div>
    </fieldset>
  );
}

type Kind = "entidade" | "unidade" | "departamento";

interface Editing {
  kind: Kind;
  /** Registro existente (edição) ou vazio (criação). */
  record?: Partial<Entidade & Unidade & Departamento>;
  /** Pai na criação: entidade_id para unidade, unidade_id para departamento. */
  parentId?: string;
}

const LABEL: Record<Kind, string> = {
  entidade: "Entidade",
  unidade: "Unidade",
  departamento: "Departamento",
};
const PATH: Record<Kind, string> = {
  entidade: "v1/iam/entidades",
  unidade: "v1/iam/unidades",
  departamento: "v1/iam/departamentos",
};

function OrgForm({ editing, onDone }: { editing: Editing; onDone: () => void }) {
  const { run, pending } = useAction();
  const r = editing.record ?? {};
  const { kind } = editing;

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const body: Record<string, unknown> = {
      nome: s("nome"),
      sigla: s("sigla"),
      slug: s("slug") || undefined,
      ativo: fd.get("ativo") === "on",
    };
    if (kind === "entidade") {
      body.documento = s("documento");
      body.regime = s("regime") || "administracao_direta";
      for (const f of CAMPOS_INSTITUCIONAIS) body[f] = s(f);
      body.data_inicio_atividade = s("data_inicio_atividade") || null;
      body.responsavel_pessoa_id = s("responsavel_pessoa_id") || null;
      body.contador_pessoa_id = s("contador_pessoa_id") || null;
    }
    if (kind !== "entidade")
      Object.assign(body, { ad_group: s("ad_group"), email: s("email"), telefone: s("telefone") });
    if (kind === "unidade")
      Object.assign(body, {
        entidade_id: r.entidade_id ?? editing.parentId,
        parent_id: r.parent_id,
        endereco: s("endereco"),
      });
    if (kind === "departamento") body.unidade_id = r.unidade_id ?? editing.parentId;

    const ok = await run(
      () =>
        r.id ? apiClient.put(`${PATH[kind]}/${r.id}`, body) : apiClient.post(PATH[kind], body),
      `${LABEL[kind]} salva`,
    );
    if (ok) onDone();
  }

  const id = (f: string) => `org-${kind}-${f}`;
  return (
    <form id="org-form" onSubmit={submit} className="flex flex-col gap-3">
      <Input
        id={id("nome")}
        name="nome"
        label="Nome *"
        required
        maxLength={200}
        defaultValue={r.nome}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <Input id={id("sigla")} name="sigla" label="Sigla" maxLength={30} defaultValue={r.sigla} />
        <Input
          id={id("slug")}
          name="slug"
          label="Slug (URL)"
          maxLength={80}
          defaultValue={r.slug}
          placeholder="gerado a partir do nome"
        />
      </div>
      {kind === "entidade" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <Input
            id={id("documento")}
            name="documento"
            label="CNPJ"
            maxLength={40}
            defaultValue={r.documento ? formatarCNPJ(r.documento) : ""}
          />
          <Select
            id={id("regime")}
            name="regime"
            label="Regime jurídico"
            options={REGIME_OPTIONS}
            defaultValue={r.regime ?? "administracao_direta"}
          />
        </div>
      )}
      {kind === "entidade" && <DadosInstitucionais r={r} id={id} />}
      {kind !== "entidade" && (
        <>
          <Input
            id={id("ad_group")}
            name="ad_group"
            label="Grupo do Active Directory"
            maxLength={200}
            defaultValue={r.ad_group}
            placeholder="CN=GRP_SETOR,OU=Grupos,DC=org,DC=gov,DC=br"
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id={id("email")}
              name="email"
              type="email"
              label="E-mail"
              maxLength={200}
              defaultValue={r.email}
            />
            <Input
              id={id("telefone")}
              name="telefone"
              label="Telefone"
              maxLength={40}
              defaultValue={r.telefone}
            />
          </div>
        </>
      )}
      {kind === "unidade" && (
        <Input
          id={id("endereco")}
          name="endereco"
          label="Endereço"
          maxLength={300}
          defaultValue={r.endereco}
        />
      )}
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          name="ativo"
          defaultChecked={r.ativo ?? true}
          className="h-4 w-4 accent-primary"
        />{" "}
        Ativo
      </label>
      <div className="flex justify-end">
        <Button type="submit" loading={pending}>
          Salvar
        </Button>
      </div>
    </form>
  );
}

export default function OrganizacaoPage() {
  const { data: tree, error, isLoading, mutate } = useApiQuery<OrgTree[]>("v1/iam/org-tree");
  const [editing, setEditing] = useState<Editing | null>(null);
  const [chefia, setChefia] = useState<(PosicaoChefia & { nome: string }) | null>(null);
  const { run } = useAction();
  const { me } = usePlataforma();
  // Administração delegada (ADR 013): a global faz tudo; a delegada, só o
  // que cobre — entidades só a global. A API confere de novo.
  const geridas = unidadesGeridas(me, tree, "iam:manage");
  const naEntidade = (entidadeId: string) =>
    geridas.global ||
    (me?.scopes ?? []).some(
      (s) =>
        s.entidade_id === entidadeId &&
        !s.unidade_id &&
        !s.departamento_id &&
        hasPermission(s.permissions, "iam:manage"),
    );
  const naUnidade = (unidadeId?: string) => !!unidadeId && geridas.unidades.has(unidadeId);
  // Chefias (ADR 090) têm permissão própria, também por área.
  const chefiaUnidades = unidadesGeridas(me, tree, "chefias:manage");
  const chefiaDeptos = departamentosGeridos(me, tree, "chefias:manage");
  const botaoChefia = (posicao: PosicaoChefia, nome: string) => (
    <Button
      variant="ghost"
      size="sm"
      aria-label={`Chefia de ${nome}`}
      onClick={() => setChefia({ ...posicao, nome })}
    >
      <UserRound size={14} aria-hidden="true" />
    </Button>
  );

  const remove = (kind: Kind, id: string) =>
    run(() => apiClient.delete(`${PATH[kind]}/${id}`), `${LABEL[kind]} removida`).then(() =>
      mutate(),
    );

  const actions = (
    kind: Kind,
    record: Editing["record"] & { id: string; nome: string },
    pode: { editar: boolean; excluir: boolean },
  ) => (
    <span className="flex shrink-0 items-center gap-1">
      {pode.editar && (
        <Button
          variant="ghost"
          size="sm"
          aria-label={`Editar ${record.nome}`}
          onClick={() => setEditing({ kind, record })}
        >
          <Pencil size={14} aria-hidden="true" />
        </Button>
      )}
      {pode.excluir && (
        <ConfirmButton
          aria-label={`Excluir ${record.nome}`}
          title={`Excluir ${LABEL[kind].toLowerCase()} "${record.nome}"?`}
          description="A exclusão é recusada se houver itens vinculados (lotações, mapeamentos AD ou estrutura filha)."
          confirmLabel="Excluir"
          onConfirm={() => remove(kind, record.id)}
        >
          <Trash2 size={14} aria-hidden="true" />
        </ConfirmButton>
      )}
    </span>
  );

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-2xl text-sm text-muted">
          Escopos organizacionais do RBAC multi-tenant. Unidades e departamentos podem ser
          vinculados a um grupo do AD, usado na sincronização do Diretório e nas salas
          departamentais do Mercúrio.
        </p>
        {geridas.global && (
          <Button onClick={() => setEditing({ kind: "entidade" })}>
            <Plus size={16} aria-hidden="true" className="mr-1" /> Nova entidade
          </Button>
        )}
      </div>

      <DataState
        loading={isLoading}
        error={error}
        onRetry={() => void mutate()}
        empty={(tree ?? []).length === 0}
        emptyTitle="Nenhuma entidade cadastrada"
        emptyDescription="Comece cadastrando o órgão da administração municipal."
      >
        <ul className="flex flex-col gap-4">
          {(tree ?? []).map((ent) => (
            <li key={ent.id}>
              <Card className="p-5">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <Building2 size={20} aria-hidden="true" className="text-primary" />
                    <div>
                      <h2 className="font-semibold">
                        {ent.nome} {ent.sigla && <span className="text-muted">({ent.sigla})</span>}
                      </h2>
                      <p className="text-xs text-muted">
                        {ent.documento ? formatarCNPJ(ent.documento) : "sem CNPJ"} ·{" "}
                        {ent.municipio_nome && ent.uf && `${ent.municipio_nome}/${ent.uf} · `}
                        {REGIME_LABEL[ent.regime ?? "administracao_direta"]} · {ent.unidades.length}{" "}
                        unidade(s)
                      </p>
                    </div>
                    {!ent.ativo && <Badge tone="warning">Inativa</Badge>}
                  </div>
                  <span className="flex items-center gap-1">
                    {naEntidade(ent.id) && (
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setEditing({ kind: "unidade", parentId: ent.id })}
                      >
                        <Plus size={14} aria-hidden="true" className="mr-1" /> Unidade
                      </Button>
                    )}
                    {actions("entidade", ent, { editar: geridas.global, excluir: geridas.global })}
                  </span>
                </div>

                {ent.unidades.length > 0 && (
                  <ul className="mt-4 flex flex-col gap-2 border-l-2 border-surface-border pl-4">
                    {ent.unidades.map((un) => (
                      <li key={un.id} className="flex flex-col gap-2">
                        <div className="flex items-center justify-between gap-2 rounded-md bg-surface-hover/60 px-3 py-2">
                          <div className="min-w-0">
                            <p className="text-sm font-medium">
                              {un.nome}{" "}
                              {un.sigla && <span className="text-muted">({un.sigla})</span>}
                              {!un.ativo && (
                                <Badge tone="warning" className="ml-2">
                                  Inativa
                                </Badge>
                              )}
                            </p>
                            {un.ad_group && (
                              <p className="truncate font-mono text-[11px] text-muted">
                                {un.ad_group}
                              </p>
                            )}
                          </div>
                          <span className="flex items-center gap-1">
                            {chefiaUnidades.unidades.has(un.id) &&
                              botaoChefia({ unidade_id: un.id }, un.nome)}
                            {naUnidade(un.id) && (
                              <>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`Nova subunidade de ${un.nome}`}
                                  onClick={() =>
                                    setEditing({
                                      kind: "unidade",
                                      parentId: ent.id,
                                      record: { parent_id: un.id },
                                    })
                                  }
                                >
                                  <Plus size={14} aria-hidden="true" className="mr-1" /> Sub.
                                </Button>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  onClick={() =>
                                    setEditing({ kind: "departamento", parentId: un.id })
                                  }
                                >
                                  <Plus size={14} aria-hidden="true" className="mr-1" /> Depto.
                                </Button>
                              </>
                            )}
                            {actions("unidade", un, {
                              editar: naUnidade(un.id),
                              excluir: un.parent_id ? naUnidade(un.parent_id) : naEntidade(ent.id),
                            })}
                          </span>
                        </div>
                        {un.departamentos.length > 0 && (
                          <ul className="ml-4 flex flex-col gap-1">
                            {un.departamentos.map((d) => (
                              <li
                                key={d.id}
                                className="flex items-center justify-between gap-2 px-3 py-1 text-sm"
                              >
                                <span className="min-w-0">
                                  {d.nome}{" "}
                                  {d.sigla && <span className="text-muted">({d.sigla})</span>}
                                  {d.ad_group && (
                                    <span className="ml-2 font-mono text-[11px] text-muted">
                                      {d.ad_group}
                                    </span>
                                  )}
                                </span>
                                <span className="flex items-center gap-1">
                                  {chefiaDeptos.departamentos.has(d.id) &&
                                    botaoChefia({ departamento_id: d.id }, d.nome)}
                                  {actions("departamento", d, {
                                    editar: naUnidade(un.id),
                                    excluir: naUnidade(un.id),
                                  })}
                                </span>
                              </li>
                            ))}
                          </ul>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </Card>
            </li>
          ))}
        </ul>
      </DataState>

      <Dialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        size="lg"
        title={
          editing
            ? `${editing.record?.id ? "Editar" : "Nova"} ${LABEL[editing.kind].toLowerCase()}`
            : ""
        }
      >
        {editing && (
          <OrgForm
            key={`${editing.kind}-${editing.record?.id ?? "new"}`}
            editing={editing}
            onDone={() => {
              setEditing(null);
              void mutate();
            }}
          />
        )}
      </Dialog>

      <Dialog
        open={chefia !== null}
        onClose={() => setChefia(null)}
        size="lg"
        title={chefia ? `Chefia de ${chefia.nome}` : ""}
      >
        {chefia && (
          <ChefiasPanel
            key={chefia.unidade_id ?? chefia.departamento_id}
            posicao={{ unidade_id: chefia.unidade_id, departamento_id: chefia.departamento_id }}
          />
        )}
      </Dialog>
    </div>
  );
}
