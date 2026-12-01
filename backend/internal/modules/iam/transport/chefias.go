package transport

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/pkg/httputil"
)

// ------------------------------------------------------------ chefias (ADR 090)

const formatoDia = "2006-01-02"

// parseDia lê um dia "AAAA-MM-DD"; vazio dá nil.
func parseDia(campo, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	d, err := time.Parse(formatoDia, v)
	if err != nil {
		return nil, apperrors.Validation(campo + ": use o formato AAAA-MM-DD")
	}
	return &d, nil
}

func formatarDia(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(formatoDia)
}

// chefiaResponse publica os dias como AAAA-MM-DD.
type chefiaResponse struct {
	domain.Chefia
	Inicio string `json:"inicio"`
	Fim    string `json:"fim,omitempty"`
}

func respostaChefia(c domain.Chefia) chefiaResponse {
	return chefiaResponse{Chefia: c, Inicio: formatarDia(&c.Inicio), Fim: formatarDia(c.Fim)}
}

type chefiaImediataResponse struct {
	domain.Posicao
	Titular      *chefiaResponse `json:"titular,omitempty"`
	EmExercicio  chefiaResponse  `json:"em_exercicio"`
	Substituicao bool            `json:"substituicao"`
}

func respostaChefiaImediata(c domain.ChefiaImediata) chefiaImediataResponse {
	out := chefiaImediataResponse{Posicao: c.Posicao, EmExercicio: respostaChefia(c.EmExercicio), Substituicao: c.Substituicao}
	if c.Titular.ID != uuid.Nil {
		t := respostaChefia(c.Titular)
		out.Titular = &t
	}
	return out
}

func (h *Handlers) ListChefias(w http.ResponseWriter, r *http.Request) {
	un, err := httputil.OptionalUUIDQuery(r, "unidade_id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	dep, err := httputil.OptionalUUIDQuery(r, "departamento_id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lista, err := h.svc.ListChefias(r.Context(), domain.Posicao{UnidadeID: un, DepartamentoID: dep})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]chefiaResponse, 0, len(lista))
	for _, c := range lista {
		out = append(out, respostaChefia(c))
	}
	httputil.WriteOK(w, out)
}

type chefiaRequest struct {
	UnidadeID      *uuid.UUID `json:"unidade_id"`
	DepartamentoID *uuid.UUID `json:"departamento_id"`
	UserID         uuid.UUID  `json:"user_id" validate:"required"`
	Papel          string     `json:"papel" validate:"required,oneof=titular substituto"`
	Ordem          int        `json:"ordem" validate:"min=0,max=99"`
	Inicio         string     `json:"inicio" validate:"required"`
	Fim            string     `json:"fim"`
	Ato            string     `json:"ato" validate:"max=300"`
}

func (h *Handlers) DesignarChefia(w http.ResponseWriter, r *http.Request) {
	var req chefiaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	inicio, err := parseDia("inicio", req.Inicio)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	fim, err := parseDia("fim", req.Fim)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.DesignarChefia(r.Context(), domain.Chefia{
		Posicao: domain.Posicao{UnidadeID: req.UnidadeID, DepartamentoID: req.DepartamentoID},
		UserID:  req.UserID, Papel: req.Papel, Ordem: req.Ordem, Inicio: *inicio, Fim: fim, Ato: req.Ato,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, respostaChefia(out))
}

type encerrarChefiaRequest struct {
	Fim string `json:"fim" validate:"required"`
}

func (h *Handlers) EncerrarChefia(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req encerrarChefiaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	fim, err := parseDia("fim", req.Fim)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.EncerrarChefia(r.Context(), id, *fim)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, respostaChefia(out))
}

func (h *Handlers) ExcluirChefia(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err == nil {
		err = h.svc.ExcluirChefia(r.Context(), id)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteNoContent(w)
}

// MinhaChefia responde a chefia imediata de quem pergunta, hoje.
func (h *Handlers) MinhaChefia(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MinhaChefia(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, respostaChefiaImediata(out))
}

// ChefiaDoUsuario responde a chefia imediata de uma conta, num dia
// (?data=AAAA-MM-DD; sem ela, hoje).
func (h *Handlers) ChefiaDoUsuario(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	dia, err := parseDia("data", r.URL.Query().Get("data"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ChefiaDoUsuario(r.Context(), id, dia)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, respostaChefiaImediata(out))
}
