package app

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/yurythx/scap/internal/platform/metrics"
)

func contadorSemCliente(t *testing.T) float64 {
	t.Helper()
	var m dto.Metric
	if err := metrics.DBConexaoSemClienteTotal.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

func TestAvisoSemCliente(t *testing.T) {
	var buf bytes.Buffer
	aviso := avisoSemCliente(slog.New(slog.NewTextHandler(&buf, nil)), time.Hour)
	antes := contadorSemCliente(t)
	aviso(context.Background())
	aviso(context.Background())
	if d := contadorSemCliente(t) - antes; d != 2 {
		t.Fatalf("contador: %v", d)
	}
	log := buf.String()
	if strings.Count(log, "conexão sem cliente") != 1 {
		t.Fatalf("um aviso por intervalo: %s", log)
	}
	if !strings.Contains(log, "TestAvisoSemCliente") {
		t.Fatalf("o aviso diz quem pediu: %s", log)
	}
}
