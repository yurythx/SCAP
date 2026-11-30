// Ativos: tipos da API e vocabulário da tela.

type Tone = "neutral" | "success" | "danger" | "warning" | "info";

export type TipoAtivo = "hardware" | "software" | "servico" | "rede" | "outro";
export type EstadoAtivo = "planejado" | "em_uso" | "manutencao" | "desativado";

export interface DiscoLocal {
  nome: string;
  bytes: number;
}

export interface ProgramaInstalado {
  nome: string;
  versao?: string;
}

export interface InventarioMaquina {
  sistema: string;
  processadores: number;
  memoria_bytes?: number;
  discos?: DiscoLocal[];
  programas?: ProgramaInstalado[];
  programas_truncado?: boolean;
}

export interface CredencialAgente {
  id: string;
  nome: string;
  unidade_id: string;
  created_at: string;
  token?: string;
}

export interface Ativo {
  id: string;
  nome: string;
  tipo: TipoAtivo;
  estado: EstadoAtivo;
  identificador: string;
  descricao: string;
  produto_id?: string;
  unidade_id?: string;
  origem?: "manual" | "agente";
  inventario?: InventarioMaquina;
  created_at?: string;
  updated_at?: string;
}

export const TIPO_ATIVO: Record<TipoAtivo, string> = {
  hardware: "Equipamento",
  software: "Sistema ou licença",
  servico: "Serviço contratado",
  rede: "Rede",
  outro: "Outro",
};

export const ESTADO_ATIVO: Record<EstadoAtivo, { label: string; tone: Tone }> = {
  planejado: { label: "Planejado", tone: "info" },
  em_uso: { label: "Em uso", tone: "success" },
  manutencao: { label: "Em manutenção", tone: "warning" },
  desativado: { label: "Desativado", tone: "neutral" },
};

/** Valor para <input type="datetime-local"> a partir de ISO (hora local). */
export function paraCampoData(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** ISO a partir do campo datetime-local (vazio = sem data). */
export function deCampoData(valor: string): string | null {
  return valor ? new Date(valor).toISOString() : null;
}
