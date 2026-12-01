package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// A difusão de um cliente só chega às conexões dele (ADR 093).
func TestDifusaoPorCliente(t *testing.T) {
	h := newHarness(t)
	dialCliente := func(cliente string) *websocket.Conn {
		t.Helper()
		tk, err := h.tickets.Issue(context.Background(), ClientInfo{UserID: uuid.NewString(), Cliente: cliente})
		if err != nil {
			t.Fatal(err)
		}
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.srv.URL, "http")+"/ws?ticket="+tk.Value, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	a, b := dialCliente("a"), dialCliente("b")
	// A inscrição automática acontece no registro; espera as duas valerem.
	time.Sleep(100 * time.Millisecond)

	if err := h.hub.Publish(context.Background(), ClienteTopic("a"), "event", map[string]string{"x": "de a"}); err != nil {
		t.Fatal(err)
	}
	if f := readFrame(t, a); f.Type != "event" || !strings.Contains(string(f.Data), "de a") {
		t.Fatalf("a recebe a difusão dele: %+v", f)
	}
	_ = b.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, raw, err := b.ReadMessage(); err == nil {
		t.Fatalf("b não pode receber a difusão de a: %s", raw)
	}

	// A difusão da plataforma continua chegando a todos.
	_ = h.hub.Publish(context.Background(), TopicBroadcast, "aviso", map[string]string{"x": "todos"})
	if f := readFrame(t, a); f.Type != "aviso" {
		t.Fatalf("aviso da plataforma: %+v", f)
	}
}

func TestTicketLevaOCliente(t *testing.T) {
	mr := miniredis.RunT(t)
	store := NewTicketStore(redis.NewClient(&redis.Options{Addr: mr.Addr()}), TicketTTL)
	cliente := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/ws/ticket", nil)
	ctx := tenancy.ComCliente(auth.WithIdentity(req.Context(), auth.Identity{Subject: "s"}), cliente)
	rec := httptest.NewRecorder()
	TicketHandler(store, testLogger())(rec, req.WithContext(ctx))
	var body struct {
		Data TicketResponse `json:"data"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("emissão: %d", rec.Code)
	}
	info, err := store.Redeem(context.Background(), body.Data.Ticket)
	if err != nil || info.Cliente != cliente.String() {
		t.Fatalf("ticket com o cliente: %+v %v", info, err)
	}
}

// O /ws fica fora do middleware de cliente: a conexão recebe o cliente do
// ticket, e a autorização das assinaturas roda com ele (ADR 093).
func TestConexaoRodaComOClienteDoTicket(t *testing.T) {
	h := newHarness(t)
	cliente := uuid.New()
	visto := make(chan uuid.UUID, 2)
	h.hub.RegisterModule("sala", func(ctx context.Context, _ ClientInfo, _ string) error {
		c, _ := tenancy.Cliente(ctx)
		visto <- c
		return nil
	}, nil)
	assinar := func(info ClientInfo) uuid.UUID {
		t.Helper()
		tk, err := h.tickets.Issue(context.Background(), info)
		if err != nil {
			t.Fatal(err)
		}
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.srv.URL, "http")+"/ws?ticket="+tk.Value, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if err := conn.WriteJSON(Frame{Type: "subscribe", Topic: "sala:1"}); err != nil {
			t.Fatal(err)
		}
		select {
		case c := <-visto:
			return c
		case <-time.After(2 * time.Second):
			t.Fatal("a assinatura não chegou ao autorizador")
		}
		return uuid.Nil
	}
	if c := assinar(ClientInfo{UserID: uuid.NewString(), Cliente: cliente.String()}); c != cliente {
		t.Fatalf("cliente do ticket no contexto: %v", c)
	}
	if c := assinar(ClientInfo{UserID: uuid.NewString()}); c != uuid.Nil {
		t.Fatalf("ticket sem cliente: %v", c)
	}
}
