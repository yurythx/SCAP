package database

import "testing"

func TestPadraoBusca(t *testing.T) {
	for _, c := range []struct{ q, like, doc string }{
		{"", "", ""},
		{"   ", "", ""},
		{"pneu", "%pneu%", ""},
		{"50%_a\\b", `%50\%\_a\\b%`, ""},
		{"123.456.789-09", "%123.456.789-09%", "12345678909"},
		{"12.345.678/0001-95", "%12.345.678/0001-95%", "12345678000195"},
		{"1234", "%1234%", ""},
	} {
		like, doc := PadraoBusca(c.q)
		if like != c.like || doc != c.doc {
			t.Errorf("PadraoBusca(%q) = (%q, %q), esperado (%q, %q)", c.q, like, doc, c.like, c.doc)
		}
	}
}

func TestTextos(t *testing.T) {
	if v := Textos(nil); v == nil || len(v) != 0 {
		t.Fatalf("Textos(nil) = %#v", v)
	}
	if v := Textos([]string{"a"}); len(v) != 1 {
		t.Fatalf("Textos = %#v", v)
	}
}

func TestPlacaBusca(t *testing.T) {
	for q, want := range map[string]string{"abc-1d23": "%ABC1D23%", " ABC1234 ": "%ABC1234%", "---": "", "": ""} {
		if got := PlacaBusca(q); got != want {
			t.Errorf("PlacaBusca(%q) = %q, esperado %q", q, got, want)
		}
	}
}
