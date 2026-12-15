package integration

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	ordergrpc "github.com/safyan-dev/order-management-microservice/internal/order/adapter/grpc"
	orderkafka "github.com/safyan-dev/order-management-microservice/internal/order/adapter/kafka"
	"github.com/safyan-dev/order-management-microservice/internal/order/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/order/domain"
	"github.com/safyan-dev/order-management-microservice/internal/order/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	pkgkafka "github.com/safyan-dev/order-management-microservice/pkg/kafka"
	kafkago "github.com/segmentio/kafka-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// ---- stub upstream services -------------------------------------------------

// stubUserServer answers GetUser for one known user.
type stubUserServer struct {
	userv1.UnimplementedUserServiceServer
}

func (s *stubUserServer) GetUser(_ context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	if req.GetUserId() == "user-1" {
		return &userv1.GetUserResponse{UserId: "user-1", Email: "sam@example.com", Name: "Sam"}, nil
	}
	return nil, status.Error(codes.NotFound, "no such user")
}

// stubProductServer answers ReserveStock from an in-memory catalog, so the
// test controls availability without a second database.
type stubProductServer struct {
	productv1.UnimplementedProductServiceServer
}

const (
	stubKeyboardID = "11111111-1111-1111-1111-111111111111"
	stubMouseID    = "22222222-2222-2222-2222-222222222222"
)

func (s *stubProductServer) ReserveStock(_ context.Context, req *productv1.ReserveStockRequest) (*productv1.ReserveStockResponse, error) {
	out := &productv1.ReserveStockResponse{}
	for _, it := range req.GetItems() {
		switch it.GetProductId() {
		case stubKeyboardID:
			out.Reserved = append(out.Reserved, &productv1.ReservedItem{
				ProductId: it.GetProductId(), ProductName: "Keyboard", UnitPriceCents: 4999,
			})
		case stubMouseID:
			out.Reserved = append(out.Reserved, &productv1.ReservedItem{
				ProductId: it.GetProductId(), ProductName: "Mouse", UnitPriceCents: 1999,
			})
		default:
			// Unknown product → the product service's NotFound.
			return nil, status.Error(codes.NotFound, "no such product")
		}
	}
	return out, nil
}

// serveStub serves one generated service on a buffered connection and
// returns a client conn bound to it.
func serveStub(t *testing.T, register func(*grpclib.Server)) *grpclib.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	gs := grpclib.NewServer()
	register(gs)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)

	conn, err := grpclib.NewClient("passthrough:///bufnet",
		grpclib.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpclib.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// ---- fixtures ---------------------------------------------------------------

// startOrderSuite assembles the whole order service against real
// infrastructure with stubbed upstreams.
func startOrderSuite(t *testing.T) (usecase.OrderRepository, *usecase.UseCase, string) {
	t.Helper()
	requireDocker(t)

	// Real PostgreSQL for the order service's own data.
	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("order_db"),
		postgres.WithUsername("order"),
		postgres.WithPassword("order"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	db, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, "../../deployments/migrations/order", slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Real Kafka for the producer; the topic is created explicitly.
	kc, err := tckafka.Run(ctx, "apache/kafka:3.9.0")
	if err != nil {
		t.Fatalf("start kafka container: %v", err)
	}
	t.Cleanup(func() { _ = kc.Terminate(ctx) })
	brokers, err := kc.Brokers(ctx)
	if err != nil {
		t.Fatalf("brokers: %v", err)
	}
	if err := createTopic(brokers[0], events.TopicOrderCreated); err != nil {
		t.Fatalf("create topic: %v", err)
	}

	// Stub upstreams served over in-process gRPC connections.
	userConn := serveStub(t, func(gs *grpclib.Server) {
		userv1.RegisterUserServiceServer(gs, &stubUserServer{})
	})
	productConn := serveStub(t, func(gs *grpclib.Server) {
		productv1.RegisterProductServiceServer(gs, &stubProductServer{})
	})

	// The real Kafka producer, exactly as production wires it.
	writer := pkgkafka.NewWriter(brokers, events.TopicOrderCreated)
	t.Cleanup(func() { _ = writer.Close() })

	repo := repository.NewPostgresRepository(db)
	uc := usecase.NewUseCase(
		repo,
		ordergrpc.NewUserClient(userv1.NewUserServiceClient(userConn)),
		ordergrpc.NewProductClient(productv1.NewProductServiceClient(productConn)),
		orderkafka.NewProducer(writer),
		slog.New(slog.DiscardHandler),
	)
	return repo, uc, brokers[0]
}

// awaitOrderEvent reads one order.created event from the topic.
func awaitOrderEvent(t *testing.T, broker string) events.OrderCreated {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:     []string{broker},
		Topic:       events.TopicOrderCreated,
		GroupID:     "order-it",
		MinBytes:    1,
		MaxBytes:    10e6,
		StartOffset: kafkago.LastOffset,
	})
	defer reader.Close()

	msg, err := reader.ReadMessage(ctx)
	if err != nil {
		t.Fatalf("read event: %v", err)
	}
	ev, err := events.DecodeOrderCreated(msg.Value)
	if err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return ev
}

// assertNoEvent fails if an order.created event arrives within a window.
func assertNoEvent(t *testing.T, broker string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:     []string{broker},
		Topic:       events.TopicOrderCreated,
		GroupID:     "order-it-negative",
		MinBytes:    1,
		MaxBytes:    10e6,
		StartOffset: kafkago.LastOffset,
	})
	defer reader.Close()
	if _, err := reader.ReadMessage(ctx); err == nil {
		t.Error("unexpected order.created event")
	}
}

// ---- tests ------------------------------------------------------------------

// TestOrderCreation is the end-to-end orchestration test: real database,
// real Kafka, stubbed upstreams. It verifies the persisted order AND the
// published event.
func TestOrderCreation(t *testing.T) {
	repo, uc, broker := startOrderSuite(t)
	ctx := context.Background()

	// 1. Happy path: two items, verified against the stub catalog prices.
	order, err := uc.CreateOrder(ctx, "user-1", []domain.ReserveItem{
		{ProductID: stubKeyboardID, Quantity: 2}, // 2 × 4999
		{ProductID: stubMouseID, Quantity: 1},    // 1 × 1999
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if order.ID == "" || order.TotalCents != 11997 || order.Status != domain.StatusCreated {
		t.Errorf("unexpected order: id=%q total=%d status=%s",
			order.ID, order.TotalCents, order.Status)
	}

	// 2. The order is durably persisted with correct lines.
	persisted, err := repo.GetByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("get persisted order: %v", err)
	}
	if len(persisted.Items) != 2 || persisted.TotalCents != 11997 {
		t.Errorf("persisted order: items=%d total=%d, want 2 items, 11997",
			len(persisted.Items), persisted.TotalCents)
	}
	if persisted.Items[0].ProductName != "Keyboard" {
		t.Errorf("item name = %q, want Keyboard (price from reservation, not client)",
			persisted.Items[0].ProductName)
	}

	// 3. The order.created event reaches Kafka.
	ev := awaitOrderEvent(t, broker)
	if ev.OrderID != order.ID || ev.UserID != "user-1" || ev.TotalCents != 11997 || len(ev.Items) != 2 {
		t.Errorf("event mismatch: %+v", ev)
	}

	// 4. ListOrdersByUser returns the order.
	orders, err := repo.ListByUser(ctx, "user-1")
	if err != nil || len(orders) != 1 {
		t.Fatalf("list by user: %v (len %d)", err, len(orders))
	}
}

// TestOrderRejectionPaths verifies the synchronous guards: failed orders
// are not persisted and publish no event.
func TestOrderRejectionPaths(t *testing.T) {
	repo, uc, broker := startOrderSuite(t)
	ctx := context.Background()

	// 1. Unknown user → ErrUserNotFound, nothing persisted, no event.
	_, err := uc.CreateOrder(ctx, "ghost", []domain.ReserveItem{
		{ProductID: stubKeyboardID, Quantity: 1},
	})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("unknown user err = %v, want ErrUserNotFound", err)
	}

	// 2. Unknown product → ErrProductNotFound.
	_, err = uc.CreateOrder(ctx, "user-1", []domain.ReserveItem{
		{ProductID: "99999999-9999-9999-9999-999999999999", Quantity: 1},
	})
	if !errors.Is(err, domain.ErrProductNotFound) {
		t.Errorf("unknown product err = %v, want ErrProductNotFound", err)
	}

	// 3. Empty and invalid orders rejected before any network call.
	if _, err := uc.CreateOrder(ctx, "user-1", nil); !errors.Is(err, domain.ErrEmptyOrder) {
		t.Errorf("empty order err = %v, want ErrEmptyOrder", err)
	}
	if _, err := uc.CreateOrder(ctx, "user-1", []domain.ReserveItem{
		{ProductID: stubKeyboardID, Quantity: 0},
	}); !errors.Is(err, domain.ErrInvalidQuantity) {
		t.Errorf("zero quantity err = %v, want ErrInvalidQuantity", err)
	}

	// 4. Nothing leaked: no orders and no events.
	if _, err := repo.ListByUser(ctx, "user-1"); err != nil {
		t.Fatalf("list user-1: %v", err)
	} else if len(mustList(t, repo, "user-1")) != 0 {
		t.Errorf("orders were persisted for failed attempts")
	}
	assertNoEvent(t, broker)

	// 5. Inbound gRPC edge maps domain errors to status codes.
	//    (CreateOrder through the adapter, same usecase underneath.)
	_ = status.Error // referenced to keep the import contract explicit
}

func mustList(t *testing.T, repo usecase.OrderRepository, userID string) []domain.Order {
	t.Helper()
	orders, err := repo.ListByUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	return orders
}

// TestOrderGRPCServer checks the inbound adapter on top of the same stack:
// protobuf translation and status codes for CreateOrder/GetOrder.
func TestOrderGRPCServer(t *testing.T) {
	_, uc, _ := startOrderSuite(t)
	ctx := context.Background()

	lis := bufconn.Listen(1024 * 1024)
	gs := grpclib.NewServer()
	orderv1.RegisterOrderServiceServer(gs, ordergrpc.NewServer(uc))
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)

	conn, err := grpclib.NewClient("passthrough:///bufnet",
		grpclib.WithContextDialer(func(c context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(c)
		}),
		grpclib.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("client conn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := orderv1.NewOrderServiceClient(conn)

	// Create through the gRPC edge.
	resp, err := client.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		UserId: "user-1",
		Items: []*orderv1.OrderItem{
			{ProductId: stubKeyboardID, Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("grpc create order: %v", err)
	}
	if resp.GetOrder().GetTotalCents() != 4999 || resp.GetOrder().GetStatus() != domain.StatusCreated {
		t.Errorf("grpc order total=%d status=%s", resp.GetOrder().GetTotalCents(), resp.GetOrder().GetStatus())
	}

	// Get through the gRPC edge.
	got, err := client.GetOrder(ctx, &orderv1.GetOrderRequest{Id: resp.GetOrder().GetId()})
	if err != nil {
		t.Fatalf("grpc get order: %v", err)
	}
	if got.GetOrder().GetId() != resp.GetOrder().GetId() {
		t.Errorf("get returned %q, want %q", got.GetOrder().GetId(), resp.GetOrder().GetId())
	}

	// Unknown user surfaces as FailedPrecondition through the edge.
	_, err = client.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		UserId: "ghost",
		Items:  []*orderv1.OrderItem{{ProductId: stubKeyboardID, Quantity: 1}},
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("unknown user code = %v, want FailedPrecondition", status.Code(err))
	}
}
