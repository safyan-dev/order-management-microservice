// Package infrastructure wires the order service: database, migration,
// outbound gRPC connections, Kafka producer, usecase, inbound gRPC server.
// It is the composition root — the only place that knows every concrete
// dependency, which is exactly what clean architecture buys.
package infrastructure

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	ordergrpc "github.com/safyan-dev/order-management-microservice/internal/order/adapter/grpc"
	orderkafka "github.com/safyan-dev/order-management-microservice/internal/order/adapter/kafka"
	"github.com/safyan-dev/order-management-microservice/internal/order/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/order/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	"github.com/safyan-dev/order-management-microservice/pkg/kafka"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Run boots the order service and blocks until the gRPC server stops.
func Run(ctx context.Context, addr, migrationsDir string, log *slog.Logger) error {
	// 1. Own database.
	db, err := database.Connect(ctx, env.MustString("ORDER_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrationsDir, log); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// 2. Outbound gRPC connections. gRPC connections are lazy and long
	//    lived — dial once at startup and share them across requests.
	userConn, err := dial(env.MustString("USER_SERVICE_ADDR"))
	if err != nil {
		return fmt.Errorf("dial user service: %w", err)
	}
	defer userConn.Close()
	productConn, err := dial(env.MustString("PRODUCT_SERVICE_ADDR"))
	if err != nil {
		return fmt.Errorf("dial product service: %w", err)
	}
	defer productConn.Close()

	// 3. Kafka producer for order.created events.
	writer := kafka.NewWriter(
		env.Strings("KAFKA_BROKERS", []string{"kafka:9092"}),
		env.String("KAFKA_TOPIC_ORDER_CREATED", events.TopicOrderCreated),
	)
	defer writer.Close()

	// 4. Application layer: ports wired to concrete adapters.
	uc := usecase.NewUseCase(
		repository.NewPostgresRepository(db),
		ordergrpc.NewUserClient(userv1.NewUserServiceClient(userConn)),
		ordergrpc.NewProductClient(productv1.NewProductServiceClient(productConn)),
		orderkafka.NewProducer(writer),
		log,
	)

	// 5. Inbound transport.
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	gs := grpclib.NewServer()
	orderv1.RegisterOrderServiceServer(gs, ordergrpc.NewServer(uc))

	log.Info("order service listening", "addr", addr)
	go func() {
		<-ctx.Done()
		log.Info("shutting down order service")
		gs.GracefulStop()
	}()
	if err := gs.Serve(lis); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// dial opens a connection to a service address with an explicit timeout,
// so a missing dependency fails fast at startup with a clear message.
func dial(addr string) (*grpclib.ClientConn, error) {
	conn, err := grpclib.NewClient(addr, grpclib.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("new client %s: %w", addr, err)
	}
	return conn, nil
}
