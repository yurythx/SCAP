package dbtest

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Entidade cria uma entidade (órgão) e devolve o id.
func Entidade(t testing.TB, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	slug := "t-" + uuid.NewString()[:12]
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO entidades (nome, slug) VALUES ($1, $1) RETURNING id`, slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// CPF devolve um CPF válido (dígitos verificadores corretos) aleatório.
func CPF() string {
	b := uuid.New()
	d := make([]int, 11)
	for i := 0; i < 9; i++ {
		d[i] = int(b[i]) % 10
	}
	for k := 9; k < 11; k++ {
		s := 0
		for i := 0; i < k; i++ {
			s += d[i] * (k + 1 - i)
		}
		r := (s * 10) % 11
		if r == 10 {
			r = 0
		}
		d[k] = r
	}
	out := ""
	for _, x := range d {
		out += fmt.Sprint(x)
	}
	return out
}

// Pessoa cria uma pessoa física no cadastro único e devolve o id.
func Pessoa(t testing.TB, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO pessoas (tipo, documento_tipo, documento, nome) VALUES ('fisica', 'cpf', $1, $2) RETURNING id`,
		CPF(), "Pessoa "+uuid.NewString()[:8]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// VinculoFixture é um vínculo funcional ativo criado para teste.
type VinculoFixture struct {
	ID, PessoaID, EntidadeID, CargoID uuid.UUID
}

// Vinculo cria pessoa, entidade, cargo e um vínculo ativo (CLT/RGPS, admitido
// em 2020-01-01, salário 3000) e devolve os ids.
func Vinculo(t testing.TB, pool *pgxpool.Pool) VinculoFixture {
	t.Helper()
	return VinculoCom(t, pool, "clt", "rgps", 3000)
}

// VinculoCom é Vinculo com regime de trabalho, de previdência e salário escolhidos.
func VinculoCom(t testing.TB, pool *pgxpool.Pool, regimeTrab, regimePrev string, salario float64) VinculoFixture {
	t.Helper()
	return VinculoEm(t, pool, Entidade(t, pool), regimeTrab, regimePrev, salario)
}

// VinculoEm é VinculoCom numa entidade já existente (vários vínculos no mesmo órgão).
func VinculoEm(t testing.TB, pool *pgxpool.Pool, entidadeID uuid.UUID, regimeTrab, regimePrev string, salario float64) VinculoFixture {
	t.Helper()
	ctx := context.Background()
	v := VinculoFixture{PessoaID: Pessoa(t, pool), EntidadeID: entidadeID}
	if err := pool.QueryRow(ctx, `INSERT INTO rh_cargos (codigo, nome, salario_base) VALUES ($1, 'Cargo', $2) RETURNING id`,
		"C-"+uuid.NewString()[:12], salario).Scan(&v.CargoID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO rh_vinculos (pessoa_id, entidade_id, cargo_id, matricula, regime_trabalho, regime_previdencia, salario_mensal, data_admissao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, '2020-01-01') RETURNING id`,
		v.PessoaID, v.EntidadeID, v.CargoID, "M-"+uuid.NewString()[:12], regimeTrab, regimePrev, salario).Scan(&v.ID); err != nil {
		t.Fatal(err)
	}
	return v
}
