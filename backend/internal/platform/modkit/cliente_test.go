package modkit

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/storage/storagetest"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// Os objetos de cada cliente ficam em c/<cliente>/ (ADR 093).
func TestUploadNaPastaDoCliente(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	ctxA := tenancy.ComCliente(context.Background(), a)
	ctxB := tenancy.ComCliente(context.Background(), b)
	st := storagetest.New()
	allowed := []string{"image/png"}

	if got := PrefixoDoCliente(context.Background(), "/blog/covers/"); got != "blog/covers" {
		t.Fatalf("sem cliente: %q", got)
	}
	tk, err := NewUpload(ctxA, st, "b", "blog/covers", "a.png", "image/png", allowed, time.Minute)
	if err != nil || !strings.HasPrefix(tk.ObjectKey, "c/"+a.String()+"/blog/covers/") {
		t.Fatalf("chave do cliente: %q %v", tk.ObjectKey, err)
	}
	if err := st.Put(context.Background(), "b", tk.ObjectKey, bytes.NewReader(make([]byte, 10)), 10, "image/png"); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfirmUpload(ctxA, st, "b", tk.ObjectKey, "blog/covers", 1024, allowed); err != nil {
		t.Fatalf("o próprio cliente confirma: %v", err)
	}
	if _, err := ConfirmUpload(ctxB, st, "b", tk.ObjectKey, "blog/covers", 1024, allowed); status(err) != 422 {
		t.Fatalf("outro cliente não usa o objeto: %v", err)
	}

	// Chave de antes do multicliente (sem cliente) segue valendo.
	if !DoPrefixo(ctxA, "blog/covers/2026/01/x.png", "blog/covers") {
		t.Fatal("chave antiga")
	}
	for _, k := range []string{"c/" + a.String() + "/outro/x.png", "c/" + a.String() + "/blog/covers/../../x", "blog/coversx/y"} {
		if DoPrefixo(ctxA, k, "blog/covers") {
			t.Errorf("%q fora do prefixo", k)
		}
	}
}
