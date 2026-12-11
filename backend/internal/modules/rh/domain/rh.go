// Package domain define as entidades e invariantes do módulo Gestão de
// Pessoas (Fase 1, ADR 092, ADR 098, ADR 099).
package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
)

const (
	RegimeEstatutario  = "estatutario"
	RegimeCLT          = "clt"
	RegimeComissionado = "comissionado"
	RegimeTemporario   = "temporario"
	RegimeEstagiario   = "estagiario"

	PrevidenciaRPPS = "rpps"
	PrevidenciaRGPS = "rgps"

	SituacaoAtivo     = "ativo"
	SituacaoAfastado  = "afastado"
	SituacaoFerias    = "ferias"
	SituacaoDesligado = "desligado"

	AfastamentoSolicitado = "solicitado"
	AfastamentoAprovado   = "aprovado"
	AfastamentoRecusado   = "recusado"
	AfastamentoCancelado  = "cancelado"
)

var (
	ErrNaoEncontrado = errors.New("rh: registro não encontrado")
	ErrConflito      = errors.New("rh: código ou matrícula já cadastrado")
	ErrInvalido      = errors.New("rh: dados inválidos")
)

type Cargo struct {
	ID          uuid.UUID `json:"id"`
	Codigo      string    `json:"codigo"`
	Nome        string    `json:"nome"`
	CBO         string    `json:"cbo"`
	SalarioBase float64   `json:"salario_base"`
	Ativo       bool      `json:"ativo"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Vinculo struct {
	ID                  uuid.UUID  `json:"id"`
	PessoaID            uuid.UUID  `json:"pessoa_id"`
	EntidadeID          uuid.UUID  `json:"entidade_id"`
	UnidadeID           *uuid.UUID `json:"unidade_id,omitempty"`
	DepartamentoID      *uuid.UUID `json:"departamento_id,omitempty"`
	CargoID             uuid.UUID  `json:"cargo_id"`
	Matricula           string     `json:"matricula"`
	RegimeTrabalho      string     `json:"regime_trabalho"`
	RegimePrevidencia   string     `json:"regime_previdencia"`
	CargaHorariaSemanal int        `json:"carga_horaria_semanal"`
	SalarioMensal       float64    `json:"salario_mensal"`
	DataAdmissao        string     `json:"data_admissao"`
	DataDesligamento    *string    `json:"data_desligamento,omitempty"`
	Situacao            string     `json:"situacao"`
	CTPSNumero          string     `json:"ctps_numero,omitempty"`
	CTPSSerie           string     `json:"ctps_serie,omitempty"`
	NITPIS              string     `json:"nit_pis,omitempty"`
	PessoaNome          string     `json:"pessoa_nome,omitempty"`
	PessoaDocumento     string     `json:"pessoa_documento,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type Afastamento struct {
	ID               uuid.UUID  `json:"id"`
	VinculoID        uuid.UUID  `json:"vinculo_id"`
	Tipo             string     `json:"tipo"`
	Inicio           string     `json:"inicio"`
	Fim              string     `json:"fim"`
	Status           string     `json:"status"`
	Observacao       string     `json:"observacao"`
	FluxoInstanciaID *uuid.UUID `json:"fluxo_instancia_id,omitempty"`
	VinculoMatricula string     `json:"vinculo_matricula,omitempty"`
	PessoaNome       string     `json:"pessoa_nome,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// FiltroVinculos restringe a listagem de vínculos. Escopo vem da identidade
// (ADR 013); Texto busca por nome, matrícula ou CPF do servidor.
type FiltroVinculos struct {
	Escopo     auth.EscopoSQL
	Texto      string
	Situacao   string
	EntidadeID *uuid.UUID
}

// FiltroAfastamentos restringe a listagem de afastamentos; o escopo é o do
// vínculo do afastamento.
type FiltroAfastamentos struct {
	Escopo    auth.EscopoSQL
	VinculoID *uuid.UUID
	Status    string
}

func ValidarCargo(c *Cargo) error {
	c.Codigo = strings.TrimSpace(c.Codigo)
	c.Nome = strings.TrimSpace(c.Nome)
	c.CBO = strings.TrimSpace(c.CBO)
	if c.Codigo == "" || c.Nome == "" || c.SalarioBase < 0 {
		return fmt.Errorf("%w: código, nome e salário base válidos são obrigatórios", ErrInvalido)
	}
	return nil
}

func ValidarVinculo(v *Vinculo) error {
	v.Matricula = strings.TrimSpace(v.Matricula)
	if v.PessoaID == uuid.Nil || v.EntidadeID == uuid.Nil || v.CargoID == uuid.Nil || v.Matricula == "" {
		return fmt.Errorf("%w: pessoa, entidade, cargo e matrícula são obrigatórios", ErrInvalido)
	}
	switch v.RegimeTrabalho {
	case RegimeEstatutario, RegimeCLT, RegimeComissionado, RegimeTemporario, RegimeEstagiario:
	default:
		return fmt.Errorf("%w: regime_trabalho inválido", ErrInvalido)
	}
	switch v.RegimePrevidencia {
	case PrevidenciaRPPS, PrevidenciaRGPS:
	default:
		return fmt.Errorf("%w: regime_previdencia inválido", ErrInvalido)
	}
	if v.RegimePrevidencia == PrevidenciaRPPS && v.RegimeTrabalho != RegimeEstatutario {
		return fmt.Errorf("%w: RPPS é exclusivo para vínculo estatutário (CLT e demais devem usar RGPS)", ErrInvalido)
	}
	if v.CargaHorariaSemanal <= 0 {
		v.CargaHorariaSemanal = 40
	}
	if v.CargaHorariaSemanal > 60 || v.SalarioMensal < 0 {
		return fmt.Errorf("%w: carga horária ou salário inválidos", ErrInvalido)
	}
	if _, err := time.Parse("2006-01-02", v.DataAdmissao); err != nil {
		return fmt.Errorf("%w: data_admissao inválida (use AAAA-MM-DD)", ErrInvalido)
	}
	if v.Situacao == "" {
		v.Situacao = SituacaoAtivo
	}
	return nil
}

func ValidarAfastamento(a *Afastamento) error {
	if a.VinculoID == uuid.Nil {
		return fmt.Errorf("%w: vinculo_id obrigatório", ErrInvalido)
	}
	switch a.Tipo {
	case "ferias", "licenca_medica", "licenca_premio", "licenca_maternidade", "licenca_paternidade", "outro":
	default:
		return fmt.Errorf("%w: tipo de afastamento inválido", ErrInvalido)
	}
	ini, err1 := time.Parse("2006-01-02", a.Inicio)
	fim, err2 := time.Parse("2006-01-02", a.Fim)
	if err1 != nil || err2 != nil || fim.Before(ini) {
		return fmt.Errorf("%w: período inválido", ErrInvalido)
	}
	return nil
}

// Repository define a persistência do módulo RH.
type Repository interface {
	ListCargos(ctx context.Context, db database.DBTX) ([]Cargo, error)
	CreateCargo(ctx context.Context, db database.DBTX, c Cargo) (Cargo, error)
	ListVinculos(ctx context.Context, db database.DBTX, f FiltroVinculos, p pagination.Params) ([]Vinculo, int64, error)
	ListVinculosDaPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) ([]Vinculo, error)
	GetVinculo(ctx context.Context, db database.DBTX, id uuid.UUID) (Vinculo, error)
	CreateVinculo(ctx context.Context, db database.DBTX, v Vinculo) (Vinculo, error)
	ListAfastamentos(ctx context.Context, db database.DBTX, f FiltroAfastamentos, p pagination.Params) ([]Afastamento, int64, error)
	GetAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID) (Afastamento, error)
	HasAfastamentoSobreposto(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, inicio, fim string) (bool, error)
	CreateAfastamento(ctx context.Context, db database.DBTX, a Afastamento) (Afastamento, error)
	DecidirAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID, status, obs string) (Afastamento, error)
	UpdateVinculoSituacao(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, situacao string) error
	SincronizarSituacaoAfastamentos(ctx context.Context, db database.DBTX, hoje string) (int, error)
	GetPessoaNome(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (string, error)
	GetPessoaNascimento(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (*time.Time, error)
	ListDependentes(ctx context.Context, db database.DBTX, servidorPessoaID uuid.UUID) ([]Dependente, error)
	GetDependente(ctx context.Context, db database.DBTX, id uuid.UUID) (Dependente, error)
	CreateDependente(ctx context.Context, db database.DBTX, d Dependente) (Dependente, error)
	EncerrarDependente(ctx context.Context, db database.DBTX, id uuid.UUID, fim string) (Dependente, error)
}

// PeriodoEmCurso diz se hoje (data local) está entre inicio e fim
// (AAAA-MM-DD, inclusive).
func PeriodoEmCurso(inicio, fim string, hoje time.Time) bool {
	ini, err1 := time.Parse("2006-01-02", inicio)
	f, err2 := time.Parse("2006-01-02", fim)
	if err1 != nil || err2 != nil {
		return false
	}
	d := time.Date(hoje.Year(), hoje.Month(), hoje.Day(), 0, 0, 0, 0, time.UTC)
	return !d.Before(ini) && !d.After(f)
}
