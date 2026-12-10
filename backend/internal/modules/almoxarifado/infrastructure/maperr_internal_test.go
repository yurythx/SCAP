package infrastructure

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
)

// Data inexistente ou fora de faixa (22007/22008) é erro do cliente (422), não 500.
func TestMapErrDadosInvalidos(t *testing.T) {
	for _, code := range []string{"22P02", "22007", "22008", "23503", "23514"} {
		if err := mapErr(&pgconn.PgError{Code: code}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: esperava ErrInvalid, obteve %v", code, err)
		}
	}
}
