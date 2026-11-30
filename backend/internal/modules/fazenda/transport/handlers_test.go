package transport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/fazenda/application"
	"github.com/yurythx/scap/internal/modules/fazenda/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/govbr"
	"github.com/yurythx/scap/internal/platform/modkit"
)

type falso struct{ err error }

func (f falso) Simular(domain.Simulacao) (domain.Simulado, error) {
	return domain.Simulado{Devido: 1}, f.err
}
func (f falso) IniciarGovBR() (govbr.Desafio, error) {
	return govbr.Desafio{URL: "https://sso.example/authorize"}, f.err
}
func (f falso) TrocarGovBR(string, string) (application.SessaoGovBR, error) {
	return application.SessaoGovBR{Sub: "ana"}, f.err
}
func (f falso) Autenticidade(context.Context, string) (domain.Autenticidade, error) {
	return domain.Autenticidade{Valido: true}, f.err
}
func (f falso) Abrir(context.Context, auth.Identity, domain.Abertura) (domain.Processo, error) {
	return domain.Processo{Numero: "000001/2026"}, f.err
}
func (f falso) Listar(context.Context, auth.Identity) ([]domain.Processo, error) {
	return []domain.Processo{}, f.err
}
func (f falso) Painel(context.Context, auth.Identity) ([]domain.PrazoPainel, error) {
	return []domain.PrazoPainel{{Nome: "relatório semestral", Situacao: domain.PrazoAtrasado}}, f.err
}
func (f falso) Alertar(context.Context, auth.Identity) (int, error) {
	return 1, f.err
}
func (f falso) Buscar(context.Context, auth.Identity, uuid.UUID) (domain.Processo, error) {
	return domain.Processo{Numero: "000001/2026"}, f.err
}
func (f falso) RegistrarConsulta(context.Context, auth.Identity, uuid.UUID) (domain.Processo, error) {
	return domain.Processo{Numero: "000001/2026"}, f.err
}
func (f falso) Exigir(context.Context, auth.Identity, uuid.UUID, bool) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) Responder(context.Context, auth.Identity, uuid.UUID, bool) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) Decidir(context.Context, auth.Identity, uuid.UUID) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) Recorrer(context.Context, auth.Identity, uuid.UUID, bool) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) GuardarReducao(context.Context, auth.Identity, uuid.UUID, int64, int) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) Parcelar(context.Context, auth.Identity, uuid.UUID, int64, int) (domain.Plano, error) {
	return domain.Plano{Estado: domain.SituacaoAguardandoPagamento}, f.err
}
func (f falso) Baixar(context.Context, auth.Identity, uuid.UUID, bool) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) MarcarExecucao(context.Context, auth.Identity, uuid.UUID, bool) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) Avisar(context.Context, auth.Identity, uuid.UUID, string, string) (string, error) {
	return "000001/2026", f.err
}
func (f falso) EmitirCertidao(context.Context, auth.Identity, uuid.UUID, domain.DadosCertidao) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) AssinarTQC(context.Context, auth.Identity, uuid.UUID, time.Time) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) GuardarSelo(context.Context, auth.Identity, uuid.UUID, int) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) GuardarIsencao(context.Context, auth.Identity, uuid.UUID, int) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) AbrirCassacao(context.Context, auth.Identity, uuid.UUID) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) PedirPeca(context.Context, auth.Identity, uuid.UUID, string, string, string) (modkit.UploadTicket, error) {
	return modkit.UploadTicket{}, f.err
}
func (f falso) GuardarPeca(context.Context, auth.Identity, uuid.UUID, string, string) (domain.Processo, error) {
	return domain.Processo{}, f.err
}
func (f falso) ReceberDUA([]domain.LinhaDUA, int) (domain.ReciboDUA, error) {
	return domain.ReciboDUA{Recibo: "entrega recebida", Linhas: 1}, f.err
}

func pedido(method, body string, quem *auth.Identity, params map[string]string) *http.Request {
	req := httptest.NewRequest(method, "/", strings.NewReader(body))
	ctx := req.Context()
	if quem != nil {
		ctx = auth.WithIdentity(ctx, *quem)
	}
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for k, v := range params {
			rctx.URLParams.Add(k, v)
		}
		ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	}
	return req.WithContext(ctx)
}

func chama(t *testing.T, h http.HandlerFunc, req *http.Request, status int) {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != status {
		t.Fatalf("status %d, esperado %d: %s", rec.Code, status, rec.Body.String())
	}
}

func TestHandlers(t *testing.T) {
	h := NewHandlers(falso{}, nil)
	id := uuid.New().String()
	quem := auth.Identity{Subject: "ana", Permissions: []string{"*"}}
	chama(t, h.Simular, pedido(http.MethodPost, "{", nil, nil), http.StatusBadRequest)
	chama(t, h.Simular, pedido(http.MethodPost, "{}", nil, nil), http.StatusOK)
	chama(t, h.IniciarGovBR, pedido(http.MethodGet, "", nil, nil), http.StatusOK)
	chama(t, h.TrocarGovBR, pedido(http.MethodPost, "{}", nil, nil), http.StatusUnprocessableEntity)
	chama(t, h.TrocarGovBR, pedido(http.MethodPost, `{"code":"c","verifier":"v"}`, nil, nil), http.StatusOK)
	chama(t, h.Autenticidade, pedido(http.MethodGet, "", nil, map[string]string{"codigo": "abc"}), http.StatusOK)
	chama(t, h.Abrir, pedido(http.MethodPost, "{}", nil, nil), http.StatusUnauthorized)
	chama(t, h.Abrir, pedido(http.MethodPost, "{", &quem, nil), http.StatusBadRequest)
	chama(t, h.Abrir, pedido(http.MethodPost, "{}", &quem, nil), http.StatusCreated)
	chama(t, h.Listar, pedido(http.MethodGet, "", nil, nil), http.StatusUnauthorized)
	chama(t, h.Listar, pedido(http.MethodGet, "", &quem, nil), http.StatusOK)
	chama(t, h.Painel, pedido(http.MethodGet, "", nil, nil), http.StatusUnauthorized)
	chama(t, h.Painel, pedido(http.MethodGet, "", &quem, nil), http.StatusOK)
	chama(t, h.Alertar, pedido(http.MethodPost, "", nil, nil), http.StatusUnauthorized)
	chama(t, h.Alertar, pedido(http.MethodPost, "", &quem, nil), http.StatusOK)
	chama(t, h.Buscar, pedido(http.MethodGet, "", nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Buscar, pedido(http.MethodGet, "", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Buscar, pedido(http.MethodGet, "", &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Exigir, pedido(http.MethodPost, "{}", nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Exigir, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Exigir, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Exigir, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Responder, pedido(http.MethodPost, "{}", nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Responder, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Responder, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Responder, pedido(http.MethodPost, `{"respondeu":true}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Decidir, pedido(http.MethodPost, "", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Decidir, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Recorrer, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Reducao, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Parcelar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Baixar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Execucao, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Avisar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Recorrer, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Recorrer, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Reducao, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Reducao, pedido(http.MethodPost, `{"milessimos":2000,"condicoes":5}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Parcelar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Parcelar, pedido(http.MethodPost, `{"total":120000,"parcelas":12}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Baixar, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Baixar, pedido(http.MethodPost, `{"primeira":true}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Execucao, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Execucao, pedido(http.MethodPost, `{"em_execucao":true}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Avisar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Avisar, pedido(http.MethodPost, `{"fato":"registro informado","orientacao":"acompanhe"}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.DUA, pedido(http.MethodPost, "{}", nil, nil), http.StatusUnauthorized)
	chama(t, h.DUA, pedido(http.MethodPost, "{", &quem, nil), http.StatusBadRequest)
	chama(t, h.DUA, pedido(http.MethodPost, `{"omitidas":1}`, &quem, nil), http.StatusCreated)
	chama(t, h.Consultar, pedido(http.MethodPost, "", nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Consultar, pedido(http.MethodPost, "", &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.Consultar, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusOK)
	cert := `{"adquirente":"Ana","transmitente":"Bia","inscricao":"1","matricula":"2","aliquota":"1%","data_instrumento":"2026-01-02"}`
	chama(t, h.Certidao, pedido(http.MethodPost, cert, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Certidao, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.Certidao, pedido(http.MethodPost, strings.Replace(cert, "2026-01-02", "ontem", 1), &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Certidao, pedido(http.MethodPost, cert, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.TQC, pedido(http.MethodPost, `{"assinado_em":"2026-01-05"}`, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.TQC, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.TQC, pedido(http.MethodPost, `{"assinado_em":"ontem"}`, &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.TQC, pedido(http.MethodPost, `{"assinado_em":"2026-01-05"}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Selo, pedido(http.MethodPost, `{"criterios":2}`, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Selo, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Selo, pedido(http.MethodPost, `{"criterios":2}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Isencao, pedido(http.MethodPost, `{"fim":2028}`, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Isencao, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusUnprocessableEntity)
	chama(t, h.Isencao, pedido(http.MethodPost, `{"fim":2028}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.Cassacao, pedido(http.MethodPost, "", nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.Cassacao, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.PedirPeca, pedido(http.MethodPost, `{"tipo":"matricula","nome":"a.pdf","content_type":"application/pdf"}`, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.PedirPeca, pedido(http.MethodPost, `{"tipo":"matricula","nome":"a.pdf","content_type":"application/pdf"}`, &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.PedirPeca, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.PedirPeca, pedido(http.MethodPost, `{"tipo":"matricula","nome":"a.pdf","content_type":"application/pdf"}`, &quem, map[string]string{"id": id}), http.StatusOK)
	chama(t, h.GuardarPeca, pedido(http.MethodPost, `{"tipo":"matricula","object_key":"k"}`, nil, map[string]string{"id": id}), http.StatusUnauthorized)
	chama(t, h.GuardarPeca, pedido(http.MethodPost, `{"tipo":"matricula","object_key":"k"}`, &quem, map[string]string{"id": "x"}), http.StatusBadRequest)
	chama(t, h.GuardarPeca, pedido(http.MethodPost, "{", &quem, map[string]string{"id": id}), http.StatusBadRequest)
	chama(t, h.GuardarPeca, pedido(http.MethodPost, `{"tipo":"matricula","object_key":"k"}`, &quem, map[string]string{"id": id}), http.StatusOK)

	ruim := NewHandlers(falso{err: errors.New("falha")}, h.logger)
	chama(t, ruim.Simular, pedido(http.MethodPost, "{}", nil, nil), http.StatusInternalServerError)
	chama(t, ruim.IniciarGovBR, pedido(http.MethodGet, "", nil, nil), http.StatusInternalServerError)
	chama(t, ruim.TrocarGovBR, pedido(http.MethodPost, `{"code":"c","verifier":"v"}`, nil, nil), http.StatusInternalServerError)
	chama(t, ruim.Autenticidade, pedido(http.MethodGet, "", nil, map[string]string{"codigo": "abc"}), http.StatusInternalServerError)
	chama(t, ruim.Abrir, pedido(http.MethodPost, "{}", &quem, nil), http.StatusInternalServerError)
	chama(t, ruim.Listar, pedido(http.MethodGet, "", &quem, nil), http.StatusInternalServerError)
	chama(t, ruim.Painel, pedido(http.MethodGet, "", &quem, nil), http.StatusInternalServerError)
	chama(t, ruim.Alertar, pedido(http.MethodPost, "", &quem, nil), http.StatusInternalServerError)
	chama(t, ruim.Buscar, pedido(http.MethodGet, "", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Exigir, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Responder, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Decidir, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Recorrer, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Reducao, pedido(http.MethodPost, `{"milessimos":2000,"condicoes":5}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Parcelar, pedido(http.MethodPost, `{"total":120000,"parcelas":12}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Baixar, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Execucao, pedido(http.MethodPost, "{}", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Avisar, pedido(http.MethodPost, `{"fato":"a","orientacao":"b"}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.DUA, pedido(http.MethodPost, `{"omitidas":1}`, &quem, nil), http.StatusInternalServerError)
	chama(t, ruim.Consultar, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Certidao, pedido(http.MethodPost, cert, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.TQC, pedido(http.MethodPost, `{"assinado_em":"2026-01-05"}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Selo, pedido(http.MethodPost, `{"criterios":2}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Isencao, pedido(http.MethodPost, `{"fim":2028}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.Cassacao, pedido(http.MethodPost, "", &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.PedirPeca, pedido(http.MethodPost, `{"tipo":"matricula","nome":"a.pdf","content_type":"application/pdf"}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
	chama(t, ruim.GuardarPeca, pedido(http.MethodPost, `{"tipo":"matricula","object_key":"k"}`, &quem, map[string]string{"id": id}), http.StatusInternalServerError)
}

func TestRotas(t *testing.T) {
	h := NewHandlers(falso{}, nil)
	r := chi.NewRouter()
	RegisterPublic(r, h)
	RegisterAuthed(r, h, slog.Default())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fazenda/govbr", nil))
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/fazenda/processos/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/fazenda/processos/", strings.NewReader("{}"))
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "ana"}))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("abrir o próprio processo: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/fazenda/processos/dua", strings.NewReader(`{"omitidas":1}`))
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "ana"}))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("dua: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/fazenda/processos/painel", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "fiscal", Permissions: []string{"fazenda:analisar"}}))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("painel: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/fazenda/processos/alertas", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "fiscal", Permissions: []string{"fazenda:analisar"}}))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alertas: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/fazenda/processos/"+uuid.New().String()+"/decisao", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Permissions: []string{"fazenda:protocolar"}}))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("sem decidir: %d", rec.Code)
	}
}
