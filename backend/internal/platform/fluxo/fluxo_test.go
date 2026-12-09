package fluxo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fluxo"
)

func fptr(v float64) *float64 { return &v }

func TestMotorDeFluxoResolucaoAlcadaEDelegacao(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	solicitante := dbtest.User(t, pool)
	chefe := dbtest.User(t, pool)
	substituto := dbtest.User(t, pool)
	diretor := dbtest.User(t, pool)
	intruso := dbtest.User(t, pool)

	store := fluxo.NewStore(pool).WithChefia(func(_ context.Context, uid uuid.UUID) (uuid.UUID, error) {
		if uid == solicitante {
			return chefe, nil
		}
		return uuid.Nil, nil
	})

	tipo := "compras.req_" + uuid.NewString()[:6]
	def, err := store.SalvarDefinicao(ctx, fluxo.Definicao{
		Tipo:      tipo,
		Nome:      "Requisição de compra",
		Descricao: "Chefia imediata + diretoria acima de R$ 10.000",
		Ativo:     true,
		Etapas: []fluxo.Etapa{
			{Nome: "Chefia imediata", AprovadorTipo: fluxo.AprovadorChefiaImediata, PrazoDiasUteis: 2, AoVencer: fluxo.AoVencerAvisar},
			{Nome: "Diretoria financeira", AprovadorTipo: fluxo.AprovadorUsuario, AprovadorRef: diretor.String(), PrazoDiasUteis: 3, AlcadaValorMin: fptr(10000), AoVencer: fluxo.AoVencerEscalar},
		},
	})
	if err != nil || len(def.Etapas) != 2 {
		t.Fatalf("SalvarDefinicao: %+v err=%v", def, err)
	}

	// Caso 1: valor abaixo da alçada (R$ 500) — apenas etapa 1 (chefia) decide e aprova o fluxo.
	inst1, err := store.Iniciar(ctx, pool, fluxo.IniciarPedido{
		Tipo: tipo, ReferenciaID: "REQ-1", SolicitanteID: solicitante, Valor: fptr(500),
	})
	if err != nil || inst1.Status != fluxo.StatusEmAndamento {
		t.Fatalf("Iniciar inst1: %+v err=%v", inst1, err)
	}
	// Intruso não autorizado -> ErrNaoAutorizado.
	if _, err := store.Decidir(ctx, pool, inst1.ID, intruso, fluxo.DecisaoAprovado, ""); !errors.Is(err, fluxo.ErrNaoAutorizado) {
		t.Fatalf("esperava ErrNaoAutorizado para intruso, veio %v", err)
	}
	// Chefe aprova e encerra porque a etapa 2 tem alçada >= 10.000.
	inst1, err = store.Decidir(ctx, pool, inst1.ID, chefe, fluxo.DecisaoAprovado, "OK")
	if err != nil || inst1.Status != fluxo.StatusAprovado || len(inst1.Decisoes) != 1 {
		t.Fatalf("aprovação etapa 1 deveria encerrar inst1: %+v err=%v", inst1, err)
	}
	if _, err := store.Decidir(ctx, pool, inst1.ID, chefe, fluxo.DecisaoAprovado, ""); !errors.Is(err, fluxo.ErrEncerrado) {
		t.Fatalf("esperava ErrEncerrado, veio %v", err)
	}

	// Caso 2: valor acima da alçada (R$ 25.000) com delegação vigente do chefe para o substituto.
	hoje := time.Now().Format("2006-01-02")
	amanha := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	if _, err := store.CriarDelegacao(ctx, fluxo.Delegacao{
		DeleganteID: chefe, DelegadoID: substituto, Tipo: tipo, Inicio: hoje, Fim: amanha,
	}); err != nil {
		t.Fatalf("CriarDelegacao: %v", err)
	}
	inst2, err := store.Iniciar(ctx, pool, fluxo.IniciarPedido{
		Tipo: tipo, ReferenciaID: "REQ-2", SolicitanteID: solicitante, Valor: fptr(25000),
	})
	if err != nil {
		t.Fatalf("Iniciar inst2: %v", err)
	}
	// Substituto decide em nome do chefe (grava decidido_por_id=substituto e em_nome_de_id=chefe).
	inst2, err = store.Decidir(ctx, pool, inst2.ID, substituto, fluxo.DecisaoAprovado, "Em substituição")
	if err != nil || inst2.Status != fluxo.StatusEmAndamento || inst2.EtapaAtual != 2 {
		t.Fatalf("inst2 deveria avançar para etapa 2: %+v err=%v", inst2, err)
	}
	if inst2.Decisoes[0].EmNomeDeID == nil || *inst2.Decisoes[0].EmNomeDeID != chefe || inst2.Decisoes[0].DecididoPorID != substituto {
		t.Fatalf("delegação não gravou os dois nomes: %+v", inst2.Decisoes[0])
	}
	// Diretor recusa sem justificativa -> erro; com justificativa -> recusado.
	if _, err := store.Decidir(ctx, pool, inst2.ID, diretor, fluxo.DecisaoRecusado, ""); !errors.Is(err, fluxo.ErrInvalido) {
		t.Fatalf("esperava ErrInvalido sem justificativa, veio %v", err)
	}
	inst2, err = store.Decidir(ctx, pool, inst2.ID, diretor, fluxo.DecisaoRecusado, "Fora do orçamento")
	if err != nil || inst2.Status != fluxo.StatusRecusado || len(inst2.Decisoes) != 2 {
		t.Fatalf("recusa deveria encerrar inst2: %+v err=%v", inst2, err)
	}
}
