package database

import "strings"

// PadraoBusca prepara um termo de busca livre para as listagens: o padrão
// ILIKE com os curingas do usuário escapados ("%" e "_" valem literalmente)
// e, quando o termo tem 11 ou 14 dígitos (CPF ou CNPJ, com ou sem máscara),
// o documento só com dígitos, para comparação exata. Termo vazio devolve
// ("", ""), que as consultas tratam como "sem filtro".
func PadraoBusca(q string) (like, documento string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", ""
	}
	documento = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, q)
	if len(documento) != 11 && len(documento) != 14 {
		documento = ""
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	return "%" + esc + "%", documento
}

// Textos devolve v ou, se nil, um slice vazio: o pgx manda nil como NULL, e
// cardinality(NULL) é NULL, não 0.
func Textos(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// PlacaBusca normaliza o termo para casar placas de veículo com ou sem hífen
// ("abc-1d23" acha "ABC1D23"), comparando com
// upper(regexp_replace(placa, '[^A-Za-z0-9]', ”, 'g')) LIKE padrão. Sem
// letras nem dígitos, devolve "" (não filtra por placa).
func PlacaBusca(q string) string {
	n := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z':
			return r
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return -1
	}, q)
	if n == "" {
		return ""
	}
	return "%" + n + "%"
}
