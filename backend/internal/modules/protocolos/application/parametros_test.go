package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yurythx/scap/internal/modules/protocolos/domain"
)

// parametrosFalsos devolve os valores do mapa; a chave em falhar dá erro.
type parametrosFalsos struct {
	valores map[string]int
	falhar  string
}

func (p parametrosFalsos) Inteiro(_ context.Context, chave string) (int, error) {
	if chave == p.falhar {
		return 0, errors.New("banco fora")
	}
	return p.valores[chave], nil
}

// O bloqueio por faltas segue os parâmetros do órgão; sem eles, o padrão
// (2 faltas, 30 dias).
func TestBloqueioSegueOsParametrosDoOrgao(t *testing.T) {
	ctx := context.Background()
	m := novoMem()
	s := NewService(nil, m, nil, nil)
	serv := domain.Servico{ExigeAgendamento: true}
	agora := time.Date(2026, 11, 16, 10, 0, 0, 0, domain.Fuso())
	m.faltas, m.ultima = 2, agora.AddDate(0, 0, -10)

	if _, err := s.horario(ctx, serv, Abertura{}, agora, nil); !errors.Is(err, domain.ErrBloqueio) {
		t.Fatalf("padrão (30 dias): %v", err)
	}
	s.parametros = parametrosFalsos{valores: map[string]int{domain.ParamFaltasParaBloquear: 2, domain.ParamDiasDeBloqueio: 7}}
	if _, err := s.horario(ctx, serv, Abertura{}, agora, nil); errors.Is(err, domain.ErrBloqueio) {
		t.Fatal("com 7 dias de bloqueio, 10 dias depois já agenda")
	}
	s.parametros = parametrosFalsos{valores: map[string]int{domain.ParamFaltasParaBloquear: 3, domain.ParamDiasDeBloqueio: 30}}
	if _, err := s.horario(ctx, serv, Abertura{}, agora, nil); errors.Is(err, domain.ErrBloqueio) {
		t.Fatal("com 3 faltas para bloquear, 2 não bloqueiam")
	}
	for _, chave := range []string{domain.ParamFaltasParaBloquear, domain.ParamDiasDeBloqueio} {
		s.parametros = parametrosFalsos{valores: map[string]int{domain.ParamFaltasParaBloquear: 2, domain.ParamDiasDeBloqueio: 30}, falhar: chave}
		if _, err := s.horario(ctx, serv, Abertura{}, agora, nil); err == nil || errors.Is(err, domain.ErrBloqueio) {
			t.Fatalf("%s fora: %v", chave, err)
		}
	}
}
