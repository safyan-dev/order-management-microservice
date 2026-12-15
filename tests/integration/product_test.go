package integration

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"testing"

	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	productgrpc "github.com/safyan-dev/order-management-microservice/internal/product/adapter/grpc"
	"github.com/safyan-dev/order-management-microservice/internal/product/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/product/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// startProductPostgres boots a throwaway PostgreSQL for the product suite.
func startProductPostgres(t *testing.T) *sql.DB {
	t.Helper()
	requireDocker(t)

	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("product_db"),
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

	if err := database.Migrate(ctx, db, "../../deployments/migrations/product", slog.Default()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// startProductServer serves the product service in-process over bufconn.
func startProductServer(t *testing.T, db *sql.DB) productv1.ProductServiceClient {
	t.Helper()

	uc := usecase.NewUseCase(
		repository.NewPostgresRepository(db),
		slog.New(slog.DiscardHandler),
	)
	lis := bufconn.Listen(1024 * 1024)
	gs := grpclib.NewServer()
	productv1.RegisterProductServiceServer(gs, productgrpc.NewServer(uc))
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
	return productv1.NewProductServiceClient(conn)
}

// TestProductFlow covers catalog CRUD and the stock reservation contract:
// reservations are atomic — partial stock shortfalls must not decrement
// any product.
func TestProductFlow(t *testing.T) {
	db := startProductPostgres(t)
	client := startProductServer(t, db)
	ctx := context.Background()

	// 1. Create two products and read them back.
	p1, err := client.CreateProduct(ctx, &productv1.CreateProductRequest{
		Name: "Keyboard", PriceCents: 4999, StockQty: 10,
	})
	if err != nil {
		t.Fatalf("create keyboard: %v", err)
	}
	p2, err := client.CreateProduct(ctx, &productv1.CreateProductRequest{
		Name: "Mouse", PriceCents: 1999, StockQty: 5,
	})
	if err != nil {
		t.Fatalf("create mouse: %v", err)
	}

	list, err := client.ListProducts(ctx, &productv1.ListProductsRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.GetProducts()) != 2 {
		t.Fatalf("list len = %d, want 2", len(list.GetProducts()))
	}

	got, err := client.GetProduct(ctx, &productv1.GetProductRequest{Id: p1.GetId()})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.GetProduct().GetName() != "Keyboard" || got.GetProduct().GetStockQty() != 10 {
		t.Errorf("got (%s, %d), want (Keyboard, 10)",
			got.GetProduct().GetName(), got.GetProduct().GetStockQty())
	}

	// 2. Reserving within stock succeeds and decrements the right products.
	if _, err := client.ReserveStock(ctx, &productv1.ReserveStockRequest{
		Items: []*productv1.OrderItem{
			{ProductId: p1.GetId(), Quantity: 3},
			{ProductId: p2.GetId(), Quantity: 2},
		},
	}); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	kb, _ := client.GetProduct(ctx, &productv1.GetProductRequest{Id: p1.GetId()})
	if kb.GetProduct().GetStockQty() != 7 {
		t.Errorf("keyboard stock = %d, want 7", kb.GetProduct().GetStockQty())
	}

	// 3. A reservation exceeding stock fails with ResourceExhausted and
	//    leaves ALL untouched stock unchanged — the atomicity guarantee.
	_, err = client.ReserveStock(ctx, &productv1.ReserveStockRequest{
		Items: []*productv1.OrderItem{
			{ProductId: p1.GetId(), Quantity: 1},  // would fit
			{ProductId: p2.GetId(), Quantity: 99}, // exceeds stock
		},
	})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("overstock reserve code = %v, want ResourceExhausted", status.Code(err))
	}
	kb, _ = client.GetProduct(ctx, &productv1.GetProductRequest{Id: p1.GetId()})
	mouse, _ := client.GetProduct(ctx, &productv1.GetProductRequest{Id: p2.GetId()})
	if kb.GetProduct().GetStockQty() != 7 || mouse.GetProduct().GetStockQty() != 3 {
		t.Errorf("stock after failed reservation: keyboard=%d mouse=%d, want 7/3",
			kb.GetProduct().GetStockQty(), mouse.GetProduct().GetStockQty())
	}

	// 4. Unknown product ids fail with NotFound.
	_, err = client.ReserveStock(ctx, &productv1.ReserveStockRequest{
		Items: []*productv1.OrderItem{
			{ProductId: "00000000-0000-0000-0000-000000000000", Quantity: 1},
		},
	})
	if status.Code(err) != codes.NotFound {
		t.Errorf("unknown product reserve code = %v, want NotFound", status.Code(err))
	}

	// 5. Invalid requests (empty, non-positive quantities) fail cleanly.
	_, err = client.ReserveStock(ctx, &productv1.ReserveStockRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("empty reserve code = %v, want InvalidArgument", status.Code(err))
	}
}

// TestProductValidation covers catalog input rules.
func TestProductValidation(t *testing.T) {
	db := startProductPostgres(t)
	client := startProductServer(t, db)
	ctx := context.Background()

	cases := []struct {
		name string
		req  *productv1.CreateProductRequest
	}{
		{"empty name", &productv1.CreateProductRequest{Name: "", PriceCents: 100, StockQty: 1}},
		{"negative price", &productv1.CreateProductRequest{Name: "X", PriceCents: -1, StockQty: 1}},
		{"negative stock", &productv1.CreateProductRequest{Name: "X", PriceCents: 100, StockQty: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.CreateProduct(ctx, tc.req)
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument", status.Code(err))
			}
		})
	}
}
