package app

import (
	"context"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yurythx/scap/internal/platform/metrics"
)

// avisoSemCliente mede as conexões do banco pegas sem cliente e fora do
// modo sistema (ADR 093) e registra, no máximo uma vez por intervalo, quem
// pediu: é a lista do que falta converter antes do modo estrito do RLS.
func avisoSemCliente(logger *slog.Logger, intervalo time.Duration) func(context.Context) {
	var mu sync.Mutex
	var ultimo time.Time
	return func(context.Context) {
		metrics.DBConexaoSemClienteTotal.Inc()
		mu.Lock()
		if time.Since(ultimo) < intervalo {
			mu.Unlock()
			return
		}
		ultimo = time.Now()
		mu.Unlock()
		logger.Warn("banco: conexão sem cliente fora do modo sistema", slog.String("origem", origem()))
	}
}

// origem devolve as chamadas do código do SCAP que levaram à conexão (sem
// as do pgx, do pool e deste aviso).
func origem() string {
	pcs := make([]uintptr, 32)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var out []string
	for {
		f, mais := frames.Next()
		if strings.Contains(f.Function, "yurythx/scap/") && !strings.Contains(f.Function, "platform/tenancy.") &&
			!strings.Contains(f.Function, "internal/app.avisoSemCliente") {
			out = append(out, f.Function)
		}
		if !mais || len(out) == 6 {
			break
		}
	}
	return strings.Join(out, " < ")
}
