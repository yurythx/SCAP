package application_test

import (
	"os"
	"testing"
)

// Os casos foram escritos com o fuso de Cuiabá (UTC−4): a instalação de
// referência. O fuso vem de SCAP_FUSO, lido na primeira consulta.
func TestMain(m *testing.M) {
	_ = os.Setenv("SCAP_FUSO", "America/Cuiaba")
	os.Exit(m.Run())
}
