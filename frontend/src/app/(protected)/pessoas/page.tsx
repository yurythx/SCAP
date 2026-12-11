"use client";

import { Pencil, Plus, UserRound } from "lucide-react";
import { useState, type FormEvent } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { PageHeader } from "@/components/plataforma/PageHeader";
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
import type { PapelPessoa, Pessoa, TipoDocumentoPessoa, TipoPessoa } from "@/lib/plataforma/types";

const PAPEL_LABEL: Record<PapelPessoa, string> = {
  servidor: "Servidor",
  fornecedor: "Fornecedor",
  contribuinte: "Contribuinte",
  cliente: "Cliente",
  cidadao: "Cidadão",
  dependente: "Dependente",
  representante: "Representante",
};

const PAPEL_OPTIONS: { value: string; label: string }[] = [
  { value: "", label: "Todos os papéis" },
  { value: "servidor", label: PAPEL_LABEL.servidor },
  { value: "fornecedor", label: PAPEL_LABEL.fornecedor },
  { value: "contribuinte", label: PAPEL_LABEL.contribuinte },
  { value: "cliente", label: PAPEL_LABEL.cliente },
  { value: "cidadao", label: PAPEL_LABEL.cidadao },
  { value: "dependente", label: PAPEL_LABEL.dependente },
  { value: "representante", label: PAPEL_LABEL.representante },
];

const TIPO_OPTIONS: { value: TipoPessoa; label: string }[] = [
  { value: "fisica", label: "Pessoa física" },
  { value: "juridica", label: "Pessoa jurídica" },
];

const DOC_TIPO_OPTIONS: { value: TipoDocumentoPessoa; label: string }[] = [
  { value: "cpf", label: "CPF" },
  { value: "cnpj", label: "CNPJ" },
  { value: "estrangeiro", label: "Documento estrangeiro" },
];

function PessoaForm({ editing, onDone }: { editing?: Pessoa; onDone: () => void }) {
  const { run, pending } = useAction();
  const [tipo, setTipo] = useState<TipoPessoa>(editing?.tipo ?? "fisica");
  const [docTipo, setDocTipo] = useState<TipoDocumentoPessoa>(editing?.documento_tipo ?? "cpf");
  const principal = editing?.enderecos?.find((e) => e.principal) ?? editing?.enderecos?.[0];

  function handleTipoChange(v: TipoPessoa) {
    setTipo(v);
    if (v === "juridica") setDocTipo("cnpj");
    else if (docTipo === "cnpj") setDocTipo("cpf");
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const nascimento = s("nascimento");
    const cep = s("cep");
    const enderecos = cep
      ? [
          {
            cep,
            logradouro: s("logradouro"),
            numero: s("numero"),
            complemento: s("complemento"),
            bairro: s("bairro"),
            municipio_ibge: s("municipio_ibge"),
            uf: s("uf").toUpperCase(),
            principal: true,
          },
        ]
      : [];

    const body: Record<string, unknown> = {
      nome: s("nome"),
      nome_social: s("nome_social"),
      nome_fantasia: s("nome_fantasia"),
      nascimento: nascimento || null,
      email: s("email"),
      telefone: s("telefone"),
      enderecos,
    };
    if (!editing) {
      body.tipo = tipo;
      body.documento_tipo = docTipo;
      body.documento = s("documento");
    }

    const ok = await run(
      () =>
        editing
          ? apiClient.put(`v1/pessoas/${editing.id}`, body)
          : apiClient.post("v1/pessoas", body),
      editing ? "Pessoa atualizada" : "Pessoa cadastrada",
    );
    if (ok) onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      {!editing && (
        <div className="grid gap-3 sm:grid-cols-3">
          <Select
            id="pessoa-tipo"
            name="tipo"
            label="Tipo *"
            value={tipo}
            onChange={(e) => handleTipoChange(e.target.value as TipoPessoa)}
            options={TIPO_OPTIONS}
          />
          <Select
            id="pessoa-doc-tipo"
            name="documento_tipo"
            label="Documento *"
            value={docTipo}
            onChange={(e) => setDocTipo(e.target.value as TipoDocumentoPessoa)}
            options={DOC_TIPO_OPTIONS}
          />
          <Input
            id="pessoa-documento"
            name="documento"
            label="Número *"
            required
            maxLength={40}
            placeholder={docTipo === "cnpj" ? "00.000.000/0001-00" : "000.000.000-00"}
          />
        </div>
      )}

      <Input
        id="pessoa-nome"
        name="nome"
        label={tipo === "juridica" ? "Razão social *" : "Nome completo *"}
        required
        maxLength={160}
        defaultValue={editing?.nome}
      />

      <div className="grid gap-3 sm:grid-cols-2">
        {tipo === "fisica" ? (
          <Input
            id="pessoa-nome-social"
            name="nome_social"
            label="Nome social"
            maxLength={160}
            defaultValue={editing?.nome_social}
          />
        ) : (
          <Input
            id="pessoa-nome-fantasia"
            name="nome_fantasia"
            label="Nome fantasia"
            maxLength={160}
            defaultValue={editing?.nome_fantasia}
          />
        )}
        <Input
          id="pessoa-nascimento"
          name="nascimento"
          type="date"
          label={tipo === "juridica" ? "Data de abertura" : "Nascimento"}
          defaultValue={editing?.nascimento ?? ""}
        />
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <Input
          id="pessoa-email"
          name="email"
          type="email"
          label="E-mail"
          maxLength={200}
          defaultValue={editing?.email}
        />
        <Input
          id="pessoa-telefone"
          name="telefone"
          label="Telefone"
          maxLength={20}
          defaultValue={editing?.telefone}
        />
      </div>

      <fieldset className="flex flex-col gap-3 rounded-lg border border-surface-border p-3">
        <legend className="px-1 text-xs font-medium text-muted">
          Endereço principal (opcional)
        </legend>
        <div className="grid gap-3 sm:grid-cols-3">
          <Input
            id="pessoa-cep"
            name="cep"
            label="CEP"
            maxLength={9}
            defaultValue={principal?.cep}
          />
          <Input
            id="pessoa-municipio"
            name="municipio_ibge"
            label="Município (IBGE)"
            maxLength={7}
            placeholder="5107602"
            defaultValue={principal?.municipio_ibge}
          />
          <Input id="pessoa-uf" name="uf" label="UF" maxLength={2} defaultValue={principal?.uf} />
        </div>
        <div className="grid gap-3 sm:grid-cols-[2fr_1fr]">
          <Input
            id="pessoa-logradouro"
            name="logradouro"
            label="Logradouro"
            maxLength={160}
            defaultValue={principal?.logradouro}
          />
          <Input
            id="pessoa-numero"
            name="numero"
            label="Número"
            maxLength={20}
            defaultValue={principal?.numero}
          />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Input
            id="pessoa-bairro"
            name="bairro"
            label="Bairro"
            maxLength={80}
            defaultValue={principal?.bairro}
          />
          <Input
            id="pessoa-complemento"
            name="complemento"
            label="Complemento"
            maxLength={80}
            defaultValue={principal?.complemento}
          />
        </div>
      </fieldset>

      <div className="flex justify-end">
        <Button type="submit" loading={pending}>
          Salvar
        </Button>
      </div>
    </form>
  );
}

export default function PessoasPage() {
  const { can } = usePlataforma();
  const [busca, setBusca] = useState("");
  const [papel, setPapel] = useState("");
  const [dialog, setDialog] = useState<{ open: boolean; editing?: Pessoa }>({ open: false });

  const params = new URLSearchParams();
  if (busca.trim()) params.set("q", busca.trim());
  if (papel) params.set("papel", papel);
  const qs = params.toString();
  const list = useApiQuery<Pessoa[]>(qs ? `v1/pessoas?${qs}` : "v1/pessoas");

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        eyebrow="Núcleo · Cadastro único"
        title="Pessoas"
        description="Cadastro único de pessoas físicas e jurídicas do órgão (ADR 098), com documento validado, endereços e papéis com base legal LGPD."
        actions={
          can("pessoas:manage") ? (
            <Button onClick={() => setDialog({ open: true })}>
              <Plus size={16} aria-hidden="true" className="mr-1" /> Nova pessoa
            </Button>
          ) : undefined
        }
      />

      <Card className="p-4">
        <div className="grid gap-3 sm:grid-cols-[1fr_220px]">
          <div className="relative">
            <Input
              id="pessoas-busca"
              label="Buscar por nome ou documento"
              placeholder="Digite nome, CPF ou CNPJ"
              value={busca}
              onChange={(e) => setBusca(e.target.value)}
            />
          </div>
          <Select
            id="pessoas-papel"
            label="Papel"
            value={papel}
            onChange={(e) => setPapel(e.target.value)}
            options={PAPEL_OPTIONS}
          />
        </div>
      </Card>

      <DataState
        loading={list.isLoading}
        error={list.error}
        onRetry={() => void list.mutate()}
        empty={(list.data ?? []).length === 0}
        emptyTitle="Nenhuma pessoa encontrada"
        emptyDescription="Cadastre pessoas físicas ou jurídicas ou ajuste os filtros de busca."
      >
        <ul className="flex flex-col divide-y divide-surface-border rounded-xl border border-surface-border bg-surface">
          {(list.data ?? []).map((p) => (
            <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 p-4">
              <div className="flex items-start gap-3">
                <UserRound size={18} aria-hidden="true" className="mt-0.5 text-primary" />
                <div>
                  <p className="font-medium">
                    {p.nome}
                    {p.nome_social && (
                      <span className="ml-2 text-xs text-muted">({p.nome_social})</span>
                    )}
                    {p.nome_fantasia && (
                      <span className="ml-2 text-xs text-muted">({p.nome_fantasia})</span>
                    )}
                  </p>
                  <p className="text-xs text-muted">
                    {p.documento_tipo.toUpperCase()}: {p.documento}
                    {p.email && ` · ${p.email}`}
                    {p.telefone && ` · ${p.telefone}`}
                  </p>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {(p.papeis ?? []).map((pp) => (
                  <Badge key={pp.papel}>{PAPEL_LABEL[pp.papel] ?? pp.papel}</Badge>
                ))}
                {can("pessoas:manage") && (
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Editar ${p.nome}`}
                    onClick={() => setDialog({ open: true, editing: p })}
                  >
                    <Pencil size={14} aria-hidden="true" />
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      </DataState>

      <Dialog
        open={dialog.open}
        onClose={() => setDialog({ open: false })}
        title={dialog.editing ? "Editar pessoa" : "Nova pessoa"}
      >
        {dialog.open && (
          <PessoaForm
            editing={dialog.editing}
            onDone={() => {
              setDialog({ open: false });
              void list.mutate();
            }}
          />
        )}
      </Dialog>
    </div>
  );
}
