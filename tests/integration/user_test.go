package integration

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"testing"
	"time"

	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	usergrpc "github.com/safyan-dev/order-management-microservice/internal/user/adapter/grpc"
	"github.com/safyan-dev/order-management-microservice/internal/user/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/user/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// startUserPostgres boots a throwaway PostgreSQL container and returns an
// open, migrated connection pool plus cleanup registration.
func startUserPostgres(t *testing.T) *sql.DB {
	t.Helper()
	requireDocker(t)

	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("user_db"),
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

	if err := database.Migrate(ctx, db, "../../deployments/migrations/user", slog.Default()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// startUserServer builds a real gRPC server backed by the given pool and
// serves it in-process over a buffered connection — the same wire protocol
// a remote deployment would use, without occupying ports.
func startUserServer(t *testing.T, db *sql.DB) userv1.UserServiceClient {
	t.Helper()

	uc := usecase.NewUseCase(
		repository.NewPostgresRepository(db),
		"test-jwt-secret",
		time.Hour,
		slog.New(slog.DiscardHandler),
	)
	lis := bufconn.Listen(1024 * 1024)
	gs := grpclib.NewServer()
	userv1.RegisterUserServiceServer(gs, usergrpc.NewServer(uc))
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
	return userv1.NewUserServiceClient(conn)
}

// TestUserServiceFlow covers the full account lifecycle against real
// infrastructure: register, login, lookup, plus the rejection paths.
func TestUserServiceFlow(t *testing.T) {
	db := startUserPostgres(t)
	client := startUserServer(t, db)
	ctx := context.Background()

	// 1. Register succeeds and returns a non-empty id.
	reg, err := client.Register(ctx, &userv1.RegisterRequest{
		Email:    "sam@example.com",
		Password: "correct-horse-battery",
		Name:     "Sam Example",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if reg.GetUserId() == "" {
		t.Fatal("register returned empty user id")
	}

	// 2. Registering the same email again is rejected with AlreadyExists.
	_, err = client.Register(ctx, &userv1.RegisterRequest{
		Email:    "SAM@example.com", // different case, same account
		Password: "another-password",
		Name:     "Duplicate",
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Errorf("duplicate register code = %v, want AlreadyExists", status.Code(err))
	}

	// 3. Login returns a usable token.
	login, err := client.Login(ctx, &userv1.LoginRequest{
		Email:    "sam@example.com",
		Password: "correct-horse-battery",
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if login.GetToken() == "" || login.GetUserId() == "" {
		t.Fatal("login returned empty token or user id")
	}

	// 4. Wrong password is rejected without revealing which part failed.
	_, err = client.Login(ctx, &userv1.LoginRequest{
		Email:    "sam@example.com",
		Password: "definitely-wrong",
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("bad login code = %v, want Unauthenticated", status.Code(err))
	}

	// 5. GetUser resolves the account created in step 1.
	got, err := client.GetUser(ctx, &userv1.GetUserRequest{UserId: reg.GetUserId()})
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.GetEmail() != "sam@example.com" || got.GetName() != "Sam Example" {
		t.Errorf("got user (%s, %s), want (sam@example.com, Sam Example)",
			got.GetEmail(), got.GetName())
	}

	// 6. Unknown ids return NotFound, not Internal.
	_, err = client.GetUser(ctx, &userv1.GetUserRequest{
		UserId: "00000000-0000-0000-0000-000000000000",
	})
	if status.Code(err) != codes.NotFound {
		t.Errorf("missing user code = %v, want NotFound", status.Code(err))
	}
}

// TestUserServiceValidation covers input rules that never reach the
// database: weak passwords and malformed emails are InvalidArgument.
func TestUserServiceValidation(t *testing.T) {
	db := startUserPostgres(t)
	client := startUserServer(t, db)
	ctx := context.Background()

	cases := []struct {
		name string
		req  *userv1.RegisterRequest
	}{
		{"short password", &userv1.RegisterRequest{
			Email: "a@example.com", Password: "short", Name: "A"}},
		{"invalid email", &userv1.RegisterRequest{
			Email: "not-an-email", Password: "long-enough-pass", Name: "A"}},
		{"empty name", &userv1.RegisterRequest{
			Email: "b@example.com", Password: "long-enough-pass", Name: ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.Register(ctx, tc.req)
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument", status.Code(err))
			}
		})
	}
}
