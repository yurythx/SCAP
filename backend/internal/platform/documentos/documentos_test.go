package documentos_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/documentos"
)

func TestDocumentosModeloEmissaoAssinaturaEVerificacao(t *testing.T) {
	pool := dbtest.Pool(t)
	store := documentos.NewStore(pool)
	ctx := context.Background()
	ator := dbtest.User(t, pool)

	cod := "portaria_ferias_" + uuid.NewString()[:6]
	mod, err := store.SalvarModelo(ctx, documentos.Modelo{
		Codigo:        cod,
		Nome:          "Portaria de Férias",
		Tipo:          "portaria",
		TemplateCorpo: "Concede férias a {{servidor}} no período de {{periodo}}.",
		Ativo:         true,
	})
	if err != nil || mod.Codigo != cod {
		t.Fatalf("SalvarModelo: %+v err=%v", mod, err)
	}

	doc, err := store.Emitir(ctx, documentos.EmitirPedido{
		ModeloCodigo: cod,
		Numero:       "001/2026",
		Exercicio:    2026,
		Titulo:       "Portaria 001/2026",
		Variaveis:    map[string]string{"servidor": "Maria Silva", "periodo": "01/01 a 30/01"},
		EmitidoPor:   &ator,
	})
	if err != nil || !strings.Contains(doc.CorpoRenderizado, "Maria Silva") || len(doc.HashSHA256) != 64 {
		t.Fatalf("Emitir: %+v err=%v", doc, err)
	}

	assinado, err := store.RegistrarAssinatura(ctx, doc.ID, documentos.AssinaturaICPBrasilA3, "Diretor Geral", "AC-SERPRO-RFB")
	if err != nil || assinado.Status != documentos.StatusAssinado || assinado.AssinadoEm == nil {
		t.Fatalf("RegistrarAssinatura: %+v err=%v", assinado, err)
	}

	verif, err := store.VerificarPublico(ctx, doc.CodigoVerificacao)
	if err != nil || verif.HashSHA256 != doc.HashSHA256 || verif.Status != documentos.StatusAssinado {
		t.Fatalf("VerificarPublico: %+v err=%v", verif, err)
	}
}
