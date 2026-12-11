package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	ErrNotFound          = errors.New("item de almoxarifado não encontrado")
	ErrConflict          = errors.New("código de item já cadastrado")
	ErrSaldoInsuficiente = errors.New("saldo insuficiente em estoque")
	ErrInvalid           = errors.New("dados de almoxarifado inválidos")
)

type Item struct {
	ID            uuid.UUID `json:"id"`
	Codigo        string    `json:"codigo"`
	Descricao     string    `json:"descricao"`
	UnidadeMedida string    `json:"unidade_medida"`
	Categoria     string    `json:"categoria"`
	EstoqueMinimo float64   `json:"estoque_minimo"`
	SaldoAtual    float64   `json:"saldo_atual"`
	CustoMedio    float64   `json:"custo_medio"`
	EhEPI         bool      `json:"eh_epi"`
	CANumero      string    `json:"ca_numero,omitempty"`
	CAValidade    *string   `json:"ca_validade,omitempty"`
	VidaUtilDias  int       `json:"vida_util_dias"`
	CodigoBarras  string    `json:"codigo_barras"`
	NCM           string    `json:"ncm"`
	Grupo         string    `json:"grupo"`
	Ativo         bool      `json:"ativo"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Movimentacao struct {
	ID               uuid.UUID  `json:"id"`
	ItemID           uuid.UUID  `json:"item_id"`
	Tipo             string     `json:"tipo"`
	Quantidade       float64    `json:"quantidade"`
	ValorUnitario    float64    `json:"valor_unitario"`
	DocumentoRef     string     `json:"documento_ref,omitempty"`
	ChaveNFe         string     `json:"chave_nfe,omitempty"`
	UnidadeDestinoID *uuid.UUID `json:"unidade_destino_id,omitempty"`
	Observacao       string     `json:"observacao,omitempty"`
	DataMovimento    string     `json:"data_movimento"`
	ItemCodigo       string     `json:"item_codigo,omitempty"`
	ItemDescricao    string     `json:"item_descricao,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type EPIEntrega struct {
	ID            uuid.UUID `json:"id"`
	ItemID        uuid.UUID `json:"item_id"`
	PessoaID      uuid.UUID `json:"pessoa_id"`
	Quantidade    float64   `json:"quantidade"`
	DataEntrega   string    `json:"data_entrega"`
	CANumero      string    `json:"ca_numero"`
	CAValidade    *string   `json:"ca_validade,omitempty"`
	Tamanho       string    `json:"tamanho,omitempty"`
	TermoAssinado bool      `json:"termo_assinado"`
	ItemDescricao string    `json:"item_descricao,omitempty"`
	PessoaNome    string    `json:"pessoa_nome,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// FiltroItens restringe a listagem do catálogo. Texto busca por código,
// descrição, código de barras ou grupo.
type FiltroItens struct {
	Texto        string
	Categoria    string
	EhEPI        *bool
	Ativo        *bool
	AbaixoMinimo bool
}

// FiltroMovimentacoes restringe o extrato de movimentações (datas AAAA-MM-DD,
// inclusive).
type FiltroMovimentacoes struct {
	ItemID *uuid.UUID
	Tipo   string
	De     string
	Ate    string
}

// FiltroEPIEntregas restringe a listagem de entregas de EPI.
type FiltroEPIEntregas struct {
	ItemID   *uuid.UUID
	PessoaID *uuid.UUID
}

var (
	codigoBarrasValido = regexp.MustCompile(`^(\d{8}|\d{12,14})?$`)
	ncmValido          = regexp.MustCompile(`^(\d{8})?$`)
)

// GrupoMax é o tamanho máximo do nome do grupo do item.
const GrupoMax = 80

// NormalizarDadosFiscais limpa e confere o código de barras (GTIN-8, 12, 13
// ou 14), o NCM (8 dígitos, pontuação removida) e o grupo do item.
func NormalizarDadosFiscais(it *Item) error {
	it.CodigoBarras = strings.TrimSpace(it.CodigoBarras)
	it.NCM = strings.NewReplacer(".", "", " ", "").Replace(strings.TrimSpace(it.NCM))
	it.Grupo = strings.TrimSpace(it.Grupo)
	if !codigoBarrasValido.MatchString(it.CodigoBarras) || !ncmValido.MatchString(it.NCM) || utf8.RuneCountInString(it.Grupo) > GrupoMax {
		return ErrInvalid
	}
	return nil
}
