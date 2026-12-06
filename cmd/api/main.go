package main

import (
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HealthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

type APIServer struct {
	pool    *pgxpool.Pool
	queries *generateddb.Queries
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}

	defer pool.Close()

	api := &APIServer{
		pool:    pool,
		queries: generateddb.New(pool),
	}

	authService := auth.NewService(api.queries)
	sessionService := auth.NewSessionService(api.queries)
	accessTokenService := auth.NewAccessTokenService(api.queries)
	secureCookies := os.Getenv("COOKIE_SECURE") == "true"

	authHandler := auth.NewHandler(
		authService,
		sessionService,
		accessTokenService,
		secureCookies,
	)

	router := chi.NewRouter()

	// Public authentiction routes.
	router.Route("/api/v1/auth", func(r chi.Router) {
		r.Post("/register", authHandler.Register)
		r.Post("/login", authHandler.Login)
	})

	// Protected API routes
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.AuthMiddleware(sessionService, next)
		})

		r.Post("/api/v1/auth/logout", authHandler.Logout)

		r.Get("/api/v1/auth/sessions", authHandler.ListSessions)
		r.Delete("/api/v1/auth/sessions/{sessionID}", authHandler.RevokeSession)

		r.Post("/api/v1/auth/tokens", authHandler.CreateAccessToken)
		r.Get("/api/v1/auth/tokens", authHandler.ListAccessTokens)
		r.Delete("/api/v1/auth/tokens/{tokenID}", authHandler.RevokeAccessToken)
	})

	// Access-token protected API routes
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.AccessTokenMiddleware(accessTokenService, next)
		})

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("profile:read", next)
		}).Get("/api/v1/me", func(w http.ResponseWriter, r *http.Request) {
			userID, ok := auth.UserIDFromContext(r.Context())
			if !ok {
				http.Error(w, "authentication context missing", http.StatusInternalServerError)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{
				"user_id": userID,
			})
		})
	})

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := api.pool.Ping(ctx); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(HealthResponse{
				Status:   "unavailable",
				Database: "disconnected",
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(HealthResponse{
			Status:   "ok",
			Database: "connected",
		})
	})

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("API server starting", "address", server.Addr)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
