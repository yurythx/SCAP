package messaging

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// O handler trabalha no cliente do evento (ADR 093).
func TestConsumer_EntregaOClienteDoEvento(t *testing.T) {
	conn := testConnection(t)
	spec := testQueueSpec(t, conn)
	publisher := NewPublisher(conn)
	consumer := NewConsumer(conn, spec.Name, 5, 3, testLogger())

	cliente := uuid.New()
	event, _ := events.New(spec.RoutingKeys[0], "nova.test", uuid.New(), map[string]string{"k": "v"})
	event.ClienteID = &cliente
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := publisher.Publish(ctx, event); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	visto := make(chan uuid.UUID, 1)
	consumeCtx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- consumer.Consume(consumeCtx, func(ctx context.Context, _ events.Event) error {
			c, _ := tenancy.Cliente(ctx)
			visto <- c
			stop()
			return nil
		})
	}()
	select {
	case c := <-visto:
		if c != cliente {
			t.Fatalf("cliente no handler = %v, quer %v", c, cliente)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("o evento não chegou ao handler")
	}
	<-done
}
