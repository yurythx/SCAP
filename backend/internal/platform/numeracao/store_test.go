package numeracao

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fuso"
)

// serieDeTeste registra uma série com nome único (o banco de teste é
// compartilhado entre os pacotes).
func serieDeTeste(t *testing.T, s Serie) string {
	t.Helper()
	s.Serie = "teste.n" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if s.Nome == "" {
		s.Nome = "Série de teste"
	}
	Registrar(s)
	return s.Serie
}

// unidadeComSiglas cria entidade e unidade com siglas e devolve a unidade.
func unidadeComSiglas(t *testing.T, pool *pgxpool.Pool, ent uuid.UUID, siglaEnt, siglaUn string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	slug := "n-" + uuid.NewString()[:12]
	if ent == uuid.Nil {
		if err := pool.QueryRow(ctx, `INSERT INTO entidades (nome, slug, sigla) VALUES ($1, $1, $2) RETURNING id`, slug, siglaEnt).Scan(&ent); err != nil {
			t.Fatal(err)
		}
	}
	var un uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO unidades (entidade_id, nome, slug, sigla) VALUES ($1, $2, $2, $3) RETURNING id`, ent, slug, siglaUn).Scan(&un); err != nil {
		t.Fatal(err)
	}
	return ent, un
}

func TestProximoPorEscopo(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	fuso.ParaTeste(t, "America/Cuiaba")
	// 01/01 às 02h em UTC ainda é 31/12 em Cuiabá: o exercício é o do fuso.
	virada := time.Date(2027, 1, 1, 2, 0, 0, 0, time.UTC)

	orgao := serieDeTeste(t, Serie{Anual: true})
	if n, err := Proximo(ctx, pool, orgao, nil, virada); err != nil || n != "000001/2026" {
		t.Fatalf("órgão: %q %v", n, err)
	}
	if n, _ := Proximo(ctx, pool, orgao, nil, virada); n != "000002/2026" {
		t.Fatalf("segue a contagem: %q", n)
	}

	ent, un1 := unidadeComSiglas(t, pool, uuid.Nil, "fms", "sec")
	_, un2 := unidadeComSiglas(t, pool, ent, "", "gab")
	_, outra := unidadeComSiglas(t, pool, uuid.Nil, "rpps", "adm")

	porEntidade := serieDeTeste(t, Serie{Escopo: EscopoEntidade, Formato: "{entidade}-{seq:3}/{ano}", Anual: true})
	for _, c := range []struct {
		un   uuid.UUID
		quer string
	}{{un1, "FMS-001/2026"}, {un2, "FMS-002/2026"}, {outra, "RPPS-001/2026"}} {
		if n, err := Proximo(ctx, pool, porEntidade, &c.un, virada); err != nil || n != c.quer {
			t.Fatalf("por entidade: %q %v, quer %s", n, err, c.quer)
		}
	}
	if _, err := Proximo(ctx, pool, porEntidade, nil, virada); !errors.Is(err, ErrSemUnidade) {
		t.Fatalf("sem unidade: %v", err)
	}

	porUnidade := serieDeTeste(t, Serie{Escopo: EscopoUnidade, Formato: "{unidade}.{seq}", Anual: false})
	for _, c := range []struct {
		un   uuid.UUID
		quer string
	}{{un1, "SEC.1"}, {un2, "GAB.1"}, {un1, "SEC.2"}} {
		if n, err := Proximo(ctx, pool, porUnidade, &c.un, virada); err != nil || n != c.quer {
			t.Fatalf("por unidade: %q %v, quer %s", n, err, c.quer)
		}
	}
	// Sem reinício anual, o exercício é 0: o ano seguinte continua.
	if n, _ := Proximo(ctx, pool, porUnidade, &un1, virada.AddDate(1, 0, 0)); n != "SEC.3" {
		t.Fatalf("sem reinício anual: %q", n)
	}

	if _, err := Proximo(ctx, pool, "teste.nao.registrada", nil, virada); !errors.Is(err, ErrSerieDesconhecida) {
		t.Fatalf("desconhecida: %v", err)
	}
	inexistente := uuid.New()
	if _, err := Proximo(ctx, pool, orgao, &inexistente, virada); err == nil {
		t.Fatal("unidade inexistente")
	}
	if _, err := Proximo(ctx, dbtest.Fail{}, orgao, nil, virada); err == nil {
		t.Fatal("leitura da série")
	}
	if _, err := Proximo(ctx, &linhas{DBTX: pool, falhar: 2}, orgao, nil, virada); err == nil {
		t.Fatal("reserva do número")
	}
}

func TestListarESalvar(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	st := NewStore(pool)
	serie := serieDeTeste(t, Serie{Anual: true})

	lista, err := st.Listar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s := achar(lista, serie); s == nil || s.Configurada || s.Formato != FormatoPadrao {
		t.Fatalf("antes de salvar, o padrão: %+v", s)
	}

	ator := dbtest.User(t, pool)
	salva, err := st.Salvar(ctx, Serie{Serie: serie, Escopo: EscopoEntidade, Formato: "{entidade}/{seq}", Anual: false}, &ator)
	if err != nil || !salva.Configurada || salva.Nome != "Série de teste" {
		t.Fatalf("salvar: %+v %v", salva, err)
	}
	if lista, _ = st.Listar(ctx); achar(lista, serie).Formato != "{entidade}/{seq}" {
		t.Fatalf("depois de salvar: %+v", achar(lista, serie))
	}
	var acoes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'numeracao.serie.salva' AND resource_id = $1`, serie).Scan(&acoes); err != nil || acoes != 1 {
		t.Fatalf("auditoria: %d %v", acoes, err)
	}
	// De novo, sem ator: atualiza a mesma linha.
	if _, err := st.Salvar(ctx, Serie{Serie: serie, Escopo: EscopoOrgao, Formato: FormatoPadrao, Anual: true}, nil); err != nil {
		t.Fatal(err)
	}

	var inv *Invalida
	if _, err := st.Salvar(ctx, Serie{Serie: serie, Escopo: EscopoEntidade, Formato: FormatoPadrao, Anual: true}, nil); !errors.As(err, &inv) {
		t.Fatalf("inválida: %v", err)
	}
	if _, err := st.Salvar(ctx, Serie{Serie: "teste.nao.registrada"}, nil); !errors.Is(err, ErrSerieDesconhecida) {
		t.Fatalf("desconhecida: %v", err)
	}

	if _, err := (&Store{pool: pool, db: dbtest.Fail{}}).Listar(ctx); err == nil {
		t.Fatal("listar com o banco fora")
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if _, err := NewStore(fechado).Salvar(ctx, Serie{Serie: serie, Escopo: EscopoOrgao, Formato: FormatoPadrao, Anual: true}, nil); err == nil {
		t.Fatal("salvar com o banco fora")
	}
}

// Cada passo da gravação, falhando, desfaz tudo.
func TestSalvarPassosFalham(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	serie := serieDeTeste(t, Serie{Anual: true})
	s := Serie{Serie: serie, Escopo: EscopoOrgao, Formato: FormatoPadrao, Anual: true}
	for nome, db := range map[string]func(tx pgx.Tx) database.DBTX{
		"leitura":   func(tx pgx.Tx) database.DBTX { return &linhas{DBTX: tx, falhar: 1} },
		"gravação":  func(tx pgx.Tx) database.DBTX { return &execs{DBTX: tx, falhar: 1} },
		"auditoria": func(tx pgx.Tx) database.DBTX { return &execs{DBTX: tx, falhar: 2} },
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := salvar(ctx, db(tx), s, nil); err == nil {
			t.Errorf("%s: a falha volta", nome)
		}
		_ = tx.Rollback(ctx)
	}
}

func achar(lista []Serie, serie string) *Serie {
	for i := range lista {
		if lista[i].Serie == serie {
			return &lista[i]
		}
	}
	return nil
}

// linhas faz falhar a n-ésima QueryRow.
type linhas struct {
	database.DBTX
	falhar, n int
}

func (l *linhas) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	l.n++
	if l.n == l.falhar {
		return dbtest.Fail{}.QueryRow(ctx, sql)
	}
	return l.DBTX.QueryRow(ctx, sql, args...)
}

// execs faz falhar o n-ésimo Exec.
type execs struct {
	database.DBTX
	falhar, n int
}

func (e *execs) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	e.n++
	if e.n == e.falhar {
		return pgconn.CommandTag{}, dbtest.ErrInjected
	}
	return e.DBTX.Exec(ctx, sql, args...)
}
