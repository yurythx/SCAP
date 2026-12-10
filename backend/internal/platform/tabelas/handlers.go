package tabelas

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

// Handlers expõe consulta e carga versionada das tabelas nacionais.
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta leitura para qualquer autenticado e carga em lote
// sob parametros:manage.
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermParametrosManage)
	operador := auth.RequireOperador(h.logger)
	r.Route("/tabelas", func(r chi.Router) {
		r.Get("/", h.Resumos)
		r.Get("/{tabela}", h.Buscar)
		r.Get("/{tabela}/{codigo}", h.Obter)
		r.With(gerir, operador).Post("/{tabela}/lote", h.CarregarLote)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrTabelaInvalida), errors.Is(err, ErrNaoEncontrado):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound(err.Error()))
	case errors.Is(err, ErrItemInvalido):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(strings.TrimPrefix(err.Error(), ErrItemInvalido.Error()+": ")))
	default:
		httputil.WriteError(w, r, h.logger, err)
	}
}

func parseIntQuery(r *http.Request, key string) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, apperrors.BadRequest(key + " inválido")
	}
	return v, nil
}

// Resumos — GET /tabelas
func (h *Handlers) Resumos(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.Resumos(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// Buscar — GET /tabelas/{tabela}?exercicio=&q=&uf=&limit=
func (h *Handlers) Buscar(w http.ResponseWriter, r *http.Request) {
	ex, err := parseIntQuery(r, "exercicio")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	lim, err := parseIntQuery(r, "limit")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.Buscar(r.Context(), chi.URLParam(r, "tabela"), Filtro{
		Exercicio: ex,
		Query:     r.URL.Query().Get("q"),
		UF:        r.URL.Query().Get("uf"),
		Limit:     lim,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// Obter — GET /tabelas/{tabela}/{codigo}?exercicio=
func (h *Handlers) Obter(w http.ResponseWriter, r *http.Request) {
	ex, err := parseIntQuery(r, "exercicio")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.Obter(r.Context(), chi.URLParam(r, "tabela"), ex, chi.URLParam(r, "codigo"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// LoteRequest é o corpo do POST /tabelas/{tabela}/lote.
type LoteRequest struct {
	Exercicio int           `json:"exercicio"`
	Versao    string        `json:"versao" validate:"required,max=40"`
	Itens     []ItemEntrada `json:"itens" validate:"required,min=1,max=5000"`
}

// LoteResponse informa quantos registros foram gravados/atualizados.
type LoteResponse struct {
	Tabela    string `json:"tabela"`
	Exercicio int    `json:"exercicio"`
	Versao    string `json:"versao"`
	Gravados  int    `json:"gravados"`
}

// CarregarLote — POST /tabelas/{tabela}/lote (parametros:manage)
func (h *Handlers) CarregarLote(w http.ResponseWriter, r *http.Request) {
	var req LoteRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	tabela := chi.URLParam(r, "tabela")
	n, err := h.store.CarregarLote(r.Context(), tabela, req.Exercicio, req.Versao, req.Itens)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, LoteResponse{
		Tabela:    tabela,
		Exercicio: req.Exercicio,
		Versao:    req.Versao,
		Gravados:  n,
	})
}
