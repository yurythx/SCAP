package application_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/iam/application"
	"github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/internal/modules/iam/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func dia(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// ausencias é o dado de afastamento da Fase 1, simulado.
type ausencias struct {
	fora map[uuid.UUID]bool
	err  error
}

func (a ausencias) Ausente(_ context.Context, id uuid.UUID, _ time.Time) (bool, error) {
	return a.fora[id], a.err
}

// orgaoComChefias: unidade-mãe > unidade > departamento, com o servidor
// lotado (principal) no departamento.
type orgaoComChefias struct {
	mae, un domain.Unidade
	dep     domain.Departamento
	perfil  domain.Perfil
}

func (e *env) orgaoComChefias() orgaoComChefias {
	ent, mae, _ := e.estrutura()
	s := e.real()
	un, err := s.SaveUnidade(e.ctx, domain.Unidade{EntidadeID: ent.ID, ParentID: &mae.ID, Nome: "Filha", Slug: slug(), Ativo: true})
	e.must(err)
	dep, err := s.SaveDepartamento(e.ctx, domain.Departamento{UnidadeID: un.ID, Nome: "Dep", Slug: slug(), Ativo: true})
	e.must(err)
	return orgaoComChefias{mae: mae, un: un, dep: dep, perfil: e.perfil("catalog:manage")}
}

func (e *env) lotar(o orgaoComChefias, user uuid.UUID, scope domain.Scope) {
	_, err := e.real().CreateLotacao(e.ctx, domain.Lotacao{UserID: user, PerfilID: o.perfil.ID, Scope: scope, Principal: true})
	e.must(err)
}

func (e *env) designar(p domain.Posicao, user uuid.UUID, papel string, ordem int, inicio string) domain.Chefia {
	c, err := e.real().DesignarChefia(e.ctx, domain.Chefia{Posicao: p, UserID: user, Papel: papel, Ordem: ordem, Inicio: dia(inicio), Ato: " Portaria "})
	e.must(err)
	return c
}

func TestChefiaImediataSobeEPassaAoSubstituto(t *testing.T) {
	e := newEnv(t)
	o := e.orgaoComChefias()
	servidor, chefeMae, chefeDep, subDep := dbtest.User(t, e.pool), dbtest.User(t, e.pool), dbtest.User(t, e.pool), dbtest.User(t, e.pool)
	e.lotar(o, servidor, domain.Scope{DepartamentoID: &o.dep.ID})
	s := e.real()
	hoje := dia("2026-03-10")

	// Ninguém designado: sem chefia.
	if _, err := s.ChefiaImediata(e.ctx, servidor, hoje); status(err) != http.StatusNotFound {
		t.Fatalf("sem chefia: %v", err)
	}
	// Só a unidade-mãe tem chefe: o departamento e a unidade sobem até ela.
	e.designar(domain.Posicao{UnidadeID: &o.mae.ID}, chefeMae, domain.PapelTitular, 0, "2026-01-01")
	c, err := s.ChefiaImediata(e.ctx, servidor, hoje)
	if err != nil || c.EmExercicio.UserID != chefeMae || *c.UnidadeID != o.mae.ID || c.Substituicao {
		t.Fatalf("chefia da mãe: %+v %v", c, err)
	}
	// Antes da designação, ninguém.
	if _, err := s.ChefiaImediata(e.ctx, servidor, dia("2025-12-31")); status(err) != http.StatusNotFound {
		t.Fatalf("antes da vigência: %v", err)
	}

	dep := domain.Posicao{DepartamentoID: &o.dep.ID}
	tit := e.designar(dep, chefeDep, domain.PapelTitular, 7, "2026-01-01")
	if tit.Ordem != 1 || tit.Ato != "Portaria" || tit.CreatedBy != "admin" {
		t.Fatalf("titular normalizado: %+v", tit)
	}
	e.designar(dep, subDep, domain.PapelSubstituto, 0, "2026-01-01")
	if c, err := s.ChefiaImediata(e.ctx, servidor, hoje); err != nil || c.EmExercicio.UserID != chefeDep || c.Substituicao || *c.DepartamentoID != o.dep.ID {
		t.Fatalf("titular do departamento: %+v %v", c, err)
	}

	// Titular afastado: o substituto responde.
	comFerias := e.real().WithAusencias(ausencias{fora: map[uuid.UUID]bool{chefeDep: true}})
	if c, err := comFerias.ChefiaImediata(e.ctx, servidor, hoje); err != nil || c.EmExercicio.UserID != subDep || !c.Substituicao || c.Titular.UserID != chefeDep {
		t.Fatalf("substituição: %+v %v", c, err)
	}
	// Os dois afastados: sobe para a mãe.
	todos := e.real().WithAusencias(ausencias{fora: map[uuid.UUID]bool{chefeDep: true, subDep: true}})
	if c, err := todos.ChefiaImediata(e.ctx, servidor, hoje); err != nil || c.EmExercicio.UserID != chefeMae {
		t.Fatalf("todos afastados: %+v %v", c, err)
	}
	falha := e.real().WithAusencias(ausencias{err: errors.New("afastamentos fora")})
	if _, err := falha.ChefiaImediata(e.ctx, servidor, hoje); err == nil {
		t.Fatal("erro dos afastamentos deveria voltar")
	}

	// A titular não é chefe de si mesma: a chefia dela é a de cima.
	e.lotar(o, chefeDep, domain.Scope{DepartamentoID: &o.dep.ID})
	if c, err := s.ChefiaImediata(e.ctx, chefeDep, hoje); err != nil || c.EmExercicio.UserID != chefeMae {
		t.Fatalf("chefia da titular: %+v %v", c, err)
	}
	// O substituto, com a titular afastada, também não é chefe de si mesmo.
	e.lotar(o, subDep, domain.Scope{DepartamentoID: &o.dep.ID})
	if c, err := comFerias.ChefiaImediata(e.ctx, subDep, hoje); err != nil || c.EmExercicio.UserID != chefeMae {
		t.Fatalf("chefia do substituto: %+v %v", c, err)
	}
	if c, err := s.ChefiaImediata(e.ctx, subDep, hoje); err != nil || c.EmExercicio.UserID != chefeDep {
		t.Fatalf("substituto com a titular presente: %+v %v", c, err)
	}

	// Lotado direto na unidade (sem departamento).
	naUnidade := dbtest.User(t, e.pool)
	e.lotar(o, naUnidade, domain.Scope{UnidadeID: &o.un.ID})
	if c, err := s.ChefiaImediata(e.ctx, naUnidade, hoje); err != nil || c.EmExercicio.UserID != chefeMae {
		t.Fatalf("lotado na unidade: %+v %v", c, err)
	}
	// Sem lotação principal numa unidade.
	if _, err := s.ChefiaImediata(e.ctx, dbtest.User(t, e.pool), hoje); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("sem lotação: %v", err)
	}

	// Pela conta e por quem pergunta.
	if c, err := s.ChefiaDoUsuario(e.ctx, servidor, &hoje); err != nil || c.EmExercicio.UserID != chefeDep {
		t.Fatalf("chefia do usuário: %+v %v", c, err)
	}
	if _, err := s.ChefiaDoUsuario(e.ctx, servidor, nil); err != nil {
		t.Fatalf("chefia de hoje: %v", err)
	}
	if _, err := s.ChefiaDoUsuario(e.ctx, uuid.New(), nil); status(err) != http.StatusNotFound {
		t.Fatalf("conta inexistente: %v", err)
	}
	if _, err := s.MinhaChefia(auth.WithIdentity(context.Background(), auth.Identity{UserID: servidor})); err != nil {
		t.Fatalf("minha chefia: %v", err)
	}
	if _, err := s.MinhaChefia(context.Background()); status(err) != http.StatusUnauthorized {
		t.Fatalf("sem identidade: %v", err)
	}
}

func TestDesignarChefiaConfereARegra(t *testing.T) {
	e := newEnv(t)
	o := e.orgaoComChefias()
	s := e.real()
	pessoa, outra := dbtest.User(t, e.pool), dbtest.User(t, e.pool)
	un := domain.Posicao{UnidadeID: &o.un.ID}
	jan, fev := dia("2026-01-01"), dia("2026-02-01")
	inexistente := uuid.New()

	casos := map[string]struct {
		in   domain.Chefia
		want int
	}{
		"papel":               {domain.Chefia{Posicao: un, UserID: pessoa, Papel: "chefe", Inicio: jan}, http.StatusUnprocessableEntity},
		"sem início":          {domain.Chefia{Posicao: un, UserID: pessoa, Papel: domain.PapelTitular}, http.StatusUnprocessableEntity},
		"fim antes":           {domain.Chefia{Posicao: un, UserID: pessoa, Papel: domain.PapelTitular, Inicio: fev, Fim: &jan}, http.StatusUnprocessableEntity},
		"sem posição":         {domain.Chefia{UserID: pessoa, Papel: domain.PapelTitular, Inicio: jan}, http.StatusUnprocessableEntity},
		"duas posições":       {domain.Chefia{Posicao: domain.Posicao{UnidadeID: &o.un.ID, DepartamentoID: &o.dep.ID}, UserID: pessoa, Papel: domain.PapelTitular, Inicio: jan}, http.StatusUnprocessableEntity},
		"unidade inexistente": {domain.Chefia{Posicao: domain.Posicao{UnidadeID: &inexistente}, UserID: pessoa, Papel: domain.PapelTitular, Inicio: jan}, http.StatusNotFound},
		"depto inexistente":   {domain.Chefia{Posicao: domain.Posicao{DepartamentoID: &inexistente}, UserID: pessoa, Papel: domain.PapelTitular, Inicio: jan}, http.StatusNotFound},
		"pessoa inexistente":  {domain.Chefia{Posicao: un, UserID: inexistente, Papel: domain.PapelTitular, Inicio: jan}, http.StatusNotFound},
	}
	for nome, c := range casos {
		if _, err := s.DesignarChefia(e.ctx, c.in); status(err) != c.want {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE users SET active = false WHERE id = $1`, outra); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DesignarChefia(e.ctx, domain.Chefia{Posicao: un, UserID: outra, Papel: domain.PapelTitular, Inicio: jan}); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("conta desativada: %v", err)
	}

	c := e.designar(un, pessoa, domain.PapelTitular, 1, "2026-01-01")
	if _, err := s.DesignarChefia(e.ctx, domain.Chefia{Posicao: un, UserID: dbtest.User(t, e.pool), Papel: domain.PapelTitular, Inicio: fev}); status(err) != http.StatusConflict {
		t.Fatalf("dois titulares: %v", err)
	}

	// Fora da área de quem designa.
	outraUnidade := dbtest.Unidade(t, e.pool)
	delegado := auth.WithIdentity(context.Background(), auth.Identity{Username: "delegado", Scopes: []auth.Scope{{
		UnidadeID: &outraUnidade, Unidades: []uuid.UUID{outraUnidade}, Permissions: []string{string(auth.PermChefiasManage)},
	}}})
	if _, err := s.DesignarChefia(delegado, domain.Chefia{Posicao: un, UserID: outra, Papel: domain.PapelSubstituto, Inicio: jan}); status(err) != http.StatusForbidden {
		t.Fatalf("fora da área: %v", err)
	}
	if _, err := s.EncerrarChefia(delegado, c.ID, fev); status(err) != http.StatusForbidden {
		t.Fatalf("encerrar fora da área: %v", err)
	}
	if err := s.ExcluirChefia(delegado, c.ID); status(err) != http.StatusForbidden {
		t.Fatalf("excluir fora da área: %v", err)
	}

	// Encerrar: não antes do início, não estende.
	if _, err := s.EncerrarChefia(e.ctx, c.ID, dia("2025-12-31")); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("fim antes do início: %v", err)
	}
	fim, err := s.EncerrarChefia(e.ctx, c.ID, dia("2026-03-31"))
	if err != nil || fim.Fim == nil || fim.EncerradaPor != "admin" {
		t.Fatalf("encerrar: %+v %v", fim, err)
	}
	if _, err := s.EncerrarChefia(e.ctx, c.ID, dia("2026-04-30")); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("estender: %v", err)
	}
	if _, err := s.EncerrarChefia(e.ctx, uuid.New(), fev); status(err) != http.StatusNotFound {
		t.Fatalf("encerrar inexistente: %v", err)
	}

	// Excluir só o que não começou.
	if err := s.ExcluirChefia(e.ctx, c.ID); status(err) != http.StatusConflict {
		t.Fatalf("excluir a que já valeu: %v", err)
	}
	futura := e.designar(domain.Posicao{DepartamentoID: &o.dep.ID}, dbtest.User(t, e.pool), domain.PapelSubstituto, 2, time.Now().AddDate(0, 1, 0).Format("2006-01-02"))
	if err := s.ExcluirChefia(e.ctx, futura.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ExcluirChefia(e.ctx, futura.ID); status(err) != http.StatusNotFound {
		t.Fatalf("excluir de novo: %v", err)
	}

	if l, err := s.ListChefias(e.ctx, un); err != nil || len(l) != 1 {
		t.Fatalf("histórico: %+v %v", l, err)
	}
	if _, err := s.ListChefias(e.ctx, domain.Posicao{}); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("listar sem posição: %v", err)
	}
	// A unidade com chefia no histórico não se apaga.
	solta := dbtest.Unidade(t, e.pool)
	e.designar(domain.Posicao{UnidadeID: &solta}, pessoa, domain.PapelTitular, 1, "2026-01-01")
	if err := s.DeleteUnidade(e.ctx, solta); status(err) != http.StatusConflict {
		t.Fatalf("apagar unidade com chefia: %v", err)
	}
}

// chefiasQueFalham derruba uma chamada do repositório das chefias.
type chefiasQueFalham struct {
	*infrastructure.Repository
	falha string
}

var errChefias = errors.New("chefias fora")

func (c chefiasQueFalham) ListChefias(ctx context.Context, db database.DBTX, p domain.Posicao) ([]domain.Chefia, error) {
	if c.falha == "ListChefias" {
		return nil, errChefias
	}
	return c.Repository.ListChefias(ctx, db, p)
}

func (c chefiasQueFalham) CreateChefia(ctx context.Context, db database.DBTX, ch domain.Chefia) (domain.Chefia, error) {
	if c.falha == "CreateChefia" {
		return domain.Chefia{}, errChefias
	}
	return c.Repository.CreateChefia(ctx, db, ch)
}

func (c chefiasQueFalham) EncerrarChefia(ctx context.Context, db database.DBTX, id uuid.UUID, fim time.Time, por string) (domain.Chefia, error) {
	if c.falha == "EncerrarChefia" {
		return domain.Chefia{}, errChefias
	}
	return c.Repository.EncerrarChefia(ctx, db, id, fim, por)
}

func (c chefiasQueFalham) LotacaoPrincipal(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Scope, bool, error) {
	if c.falha == "LotacaoPrincipal" {
		return domain.Scope{}, false, errChefias
	}
	return c.Repository.LotacaoPrincipal(ctx, db, id)
}

func (c chefiasQueFalham) ChefiasVigentes(ctx context.Context, db database.DBTX, p domain.Posicao, d time.Time) ([]domain.Chefia, error) {
	if c.falha == "ChefiasVigentes" {
		return nil, errChefias
	}
	return c.Repository.ChefiasVigentes(ctx, db, p, d)
}

func (c chefiasQueFalham) GetUnidade(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Unidade, error) {
	if c.falha == "GetUnidade" {
		return domain.Unidade{}, errChefias
	}
	return c.Repository.GetUnidade(ctx, db, id)
}

func (c chefiasQueFalham) UnidadeAcima(ctx context.Context, db database.DBTX, id uuid.UUID) (*uuid.UUID, error) {
	if c.falha == "UnidadeAcima" {
		return nil, errChefias
	}
	return c.Repository.UnidadeAcima(ctx, db, id)
}

func TestChefiasPropagamFalhasDoRepositorio(t *testing.T) {
	e := newEnv(t)
	o := e.orgaoComChefias()
	servidor := dbtest.User(t, e.pool)
	e.lotar(o, servidor, domain.Scope{UnidadeID: &o.un.ID})
	c := e.designar(domain.Posicao{UnidadeID: &o.mae.ID}, dbtest.User(t, e.pool), domain.PapelTitular, 1, "2026-01-01")
	hoje := dia("2026-03-10")
	com := func(falha string) *application.Service {
		return application.NewService(e.pool, chefiasQueFalham{Repository: infrastructure.NewRepository(), falha: falha}, nil)
	}
	chamadas := map[string]func(s *application.Service) error{
		"ListChefias": func(s *application.Service) error {
			_, err := s.ListChefias(e.ctx, domain.Posicao{UnidadeID: &o.un.ID})
			return err
		},
		"CreateChefia": func(s *application.Service) error {
			_, err := s.DesignarChefia(e.ctx, domain.Chefia{Posicao: domain.Posicao{UnidadeID: &o.un.ID}, UserID: servidor, Papel: domain.PapelTitular, Inicio: hoje})
			return err
		},
		"EncerrarChefia":   func(s *application.Service) error { _, err := s.EncerrarChefia(e.ctx, c.ID, hoje); return err },
		"LotacaoPrincipal": func(s *application.Service) error { _, err := s.ChefiaImediata(e.ctx, servidor, hoje); return err },
		"ChefiasVigentes":  func(s *application.Service) error { _, err := s.ChefiaImediata(e.ctx, servidor, hoje); return err },
		"UnidadeAcima":     func(s *application.Service) error { _, err := s.ChefiaImediata(e.ctx, servidor, hoje); return err },
	}
	for falha, chamar := range chamadas {
		if err := chamar(com(falha)); !errors.Is(err, errChefias) {
			t.Errorf("%s: %v", falha, err)
		}
	}
	// A posição da designação que não se lê barra encerrar e excluir.
	if _, err := com("GetUnidade").EncerrarChefia(e.ctx, c.ID, hoje); !errors.Is(err, errChefias) {
		t.Errorf("encerrar sem a posição: %v", err)
	}
	if err := com("GetUnidade").ExcluirChefia(e.ctx, c.ID); !errors.Is(err, errChefias) {
		t.Errorf("excluir sem a posição: %v", err)
	}
}
