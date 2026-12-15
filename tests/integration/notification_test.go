package integration

import (
	"context"
	"log/slog"
	"testing"
	"time"

	notificationkafka "github.com/safyan-dev/order-management-microservice/internal/notification/adapter/kafka"
	"github.com/safyan-dev/order-management-microservice/internal/notification/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	pkgkafka "github.com/safyan-dev/order-management-microservice/pkg/kafka"
	kafkago "github.com/segmentio/kafka-go"
	"github.com/testcontainers/testcontainers-go/modules/kafka"
)

// recorderHandler implements usecase.EventHandler and records delivered
// events on a channel, so the test can assert what actually arrived
// through the real broker.
type recorderHandler struct {
	received chan events.OrderCreated
}

func newRecorderHandler() *recorderHandler {
	return &recorderHandler{received: make(chan events.OrderCreated, 16)}
}

func (r *recorderHandler) HandleOrderCreated(_ context.Context, ev events.OrderCreated) error {
	r.received <- ev
	return nil
}

// startKafka boots a throwaway Kafka broker (KRaft mode — no Zookeeper)
// and creates the order.created topic for the test.
func startKafka(t *testing.T) (brokers []string) {
	t.Helper()
	requireDocker(t)

	ctx := context.Background()
	container, err := kafka.Run(ctx, "apache/kafka:3.9.0")
	if err != nil {
		t.Fatalf("start kafka container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	brokerList, err := container.Brokers(ctx)
	if err != nil {
		t.Fatalf("brokers: %v", err)
	}

	// Topics are created explicitly; tests must not depend on broker-side
	// auto-creation being enabled.
	if err := createTopic(brokerList[0], events.TopicOrderCreated); err != nil {
		t.Fatalf("create topic: %v", err)
	}
	return brokerList
}

func createTopic(broker, topic string) error {
	conn := &kafkago.Client{Addr: kafkago.TCP(broker)}
	_, err := conn.CreateTopics(context.Background(), &kafkago.CreateTopicsRequest{
		Topics: []kafkago.TopicConfig{{
			Topic:             topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		}},
	})
	return err
}

// awaitEvent fails the test if no event arrives within the deadline.
func awaitEvent(t *testing.T, h *recorderHandler) events.OrderCreated {
	t.Helper()
	select {
	case ev := <-h.received:
		return ev
	case <-time.After(60 * time.Second):
		t.Fatal("event was not delivered within deadline")
		return events.OrderCreated{}
	}
}

// TestNotificationConsumer runs the real consume loop against a real
// broker: publish two events, assert both reach the handler in order.
func TestNotificationConsumer(t *testing.T) {
	brokers := startKafka(t)

	writer := pkgkafka.NewWriter(brokers, events.TopicOrderCreated)
	t.Cleanup(func() { _ = writer.Close() })

	reader := pkgkafka.NewReader(brokers, events.TopicOrderCreated, "notification-it")
	t.Cleanup(func() { _ = reader.Close() })

	handler := newRecorderHandler()
	consumer := notificationkafka.NewConsumer(reader, handler, slog.New(slog.DiscardHandler))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	// 1. Publish the first event.
	ev1 := events.OrderCreated{
		OrderID:    "order-1",
		UserID:     "user-1",
		TotalCents: 6998,
		Items: []events.OrderItem{
			{ProductID: "p1", ProductName: "Keyboard", Quantity: 1, UnitPriceCents: 4999},
			{ProductID: "p2", ProductName: "Mouse", Quantity: 1, UnitPriceCents: 1999},
		},
		CreatedAt: time.Now().UTC(),
	}
	body, err := ev1.Encode()
	if err != nil {
		t.Fatalf("encode event: %v", err)
	}
	if err := pkgkafka.Publish(ctx, writer, []byte(ev1.OrderID), body); err != nil {
		t.Fatalf("publish event 1: %v", err)
	}

	// 2. It must arrive through broker → reader → handler.
	got1 := awaitEvent(t, handler)
	if got1.OrderID != "order-1" || got1.TotalCents != 6998 || len(got1.Items) != 2 {
		t.Errorf("got %+v, want order-1 with 2 items", got1)
	}

	// 3. A second event on the same reader also arrives (loop keeps running).
	ev2 := ev1
	ev2.OrderID = "order-2"
	body2, _ := ev2.Encode()
	if err := pkgkafka.Publish(ctx, writer, []byte(ev2.OrderID), body2); err != nil {
		t.Fatalf("publish event 2: %v", err)
	}
	got2 := awaitEvent(t, handler)
	if got2.OrderID != "order-2" {
		t.Errorf("got %q, want order-2", got2.OrderID)
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("consumer loop returned error: %v", err)
	}
}

// TestNotificationHandlerValidation pins the usecase's contract without a
// broker: events without an order id are rejected, which makes the
// consumer retry them instead of committing.
func TestNotificationHandlerValidation(t *testing.T) {
	n := usecase.NewNotifier(slog.New(slog.DiscardHandler))
	if err := n.HandleOrderCreated(context.Background(), events.OrderCreated{}); err == nil {
		t.Error("empty event should be rejected")
	}
}
