package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"wh-gateway/graph"
	"wh-gateway/internal/client"
	"wh-gateway/internal/config"
	"wh-gateway/internal/loader"
	"wh-gateway/internal/middleware"
	"wh-gateway/internal/pb"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ForwardRequestIDInterceptor otomatis meneruskan request_id dari Chi ke gRPC Metadata
func ForwardRequestIDInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		reqID := middleware.GetRequestID(ctx)
		if reqID != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", reqID)
		} else {
			// Fallback if ID is missing from Chi context but needed for gRPC chain
			ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", "gateway-"+time.Now().Format("150405"))
		}

		// Ambil token dari context (disuntikkan oleh AuthMiddleware) dan teruskan ke gRPC metadata
		if token := middleware.GetToken(ctx); token != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := config.LoadConfig()

	// 1. Inisialisasi gRPC Clients
	authConn, err := grpc.NewClient(
		cfg.AuthServiceAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(ForwardRequestIDInterceptor()),
	)
	if err != nil {
		logger.Error("Failed to connect to Auth Service", "error", err)
		os.Exit(1)
	}
	authClient := pb.NewAuthServiceClient(authConn)

	auditConn, err := grpc.NewClient(
		cfg.AuditServiceAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(ForwardRequestIDInterceptor()),
	)
	if err != nil {
		logger.Error("Failed to connect to Audit Service", "error", err)
		os.Exit(1)
	}
	auditClient := pb.NewAuditServiceClient(auditConn)

	// 2. Inisialisasi REST Client
	warehouseClient := client.NewWarehouseClient(cfg.WarehouseApiUrl)

	// 3. Setup GraphQL Resolver
	srv := handler.NewDefaultServer(graph.NewExecutableSchema(graph.Config{
		Resolvers: &graph.Resolver{
			AuthClient:      authClient,
			AuditClient:     auditClient,
			WarehouseClient: warehouseClient,
		},
	}))

	// Tambahkan proteksi DoS (Complexity & Depth Limit)
	srv.Use(extension.FixedComplexityLimit(100)) // Maksimal bobot query
	if os.Getenv("APP_ENV") != "production" {
		srv.Use(extension.Introspection{})
	}

	// Tambahkan ErrorPresenter agar format error di GraphQL lebih informatif
	srv.SetErrorPresenter(func(ctx context.Context, e error) *gqlerror.Error {
		err := graphql.DefaultErrorPresenter(ctx, e)

		// Cek jika ini adalah error gRPC
		if st, ok := status.FromError(e); ok {
			switch st.Code() {
			case codes.Unauthenticated:
				err.Message = "Authentication required"
				err.Extensions = map[string]interface{}{"code": "UNAUTHENTICATED", "http_status": 401}
			case codes.PermissionDenied:
				err.Message = "You don't have permission to access this resource"
				err.Extensions = map[string]interface{}{"code": "FORBIDDEN", "http_status": 403}
			case codes.Unavailable:
				err.Message = "Downstream service is unavailable"
				err.Extensions = map[string]interface{}{"code": "SERVICE_UNAVAILABLE", "http_status": 503}
			}
			return err
		}

		// Log error asli untuk internal (server log)

		// Berikan pesan yang lebih user-friendly jika error bersifat internal
		message := err.Message
		if strings.Contains(strings.ToLower(message), "connection") || strings.Contains(strings.ToLower(message), "refused") {
			message = "Service is temporarily unavailable. Please try again later."
		}

		err.Extensions = map[string]interface{}{
			"message": message,
			"status":  "Internal Server Error",
		}

		return err
	})

	// 4. Setup chi Router
	r := chi.NewRouter()

	// Middleware Global
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"}, // Sesuaikan dengan domain CMS kamu nanti
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Request-ID"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.Logger(logger))

	// Health Check
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "UP"})
	})

	r.Handle("/", playground.Handler("GraphQL playground", "/query"))

	// Middleware stack untuk GraphQL: Auth -> DataLoader
	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddleware(authClient))
		r.Use(loader.Middleware(authClient))
		r.Handle("/query", srv)
	})

	// 5. HTTP Server dengan Graceful Shutdown
	httpSrv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("Gateway started", "port", cfg.AppPort)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Server error", "error", err)
		}
	}()

	// Wait for interrupt
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	logger.Info("Shutting down gateway...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpSrv.Shutdown(ctx); err != nil {
		logger.Error("Graceful shutdown failed", "error", err)
	}
	logger.Info("Gateway stopped gracefully")
}
