package main

import (
	"log/slog"
	"net/http"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/csrf"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/idempotency"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/observability"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/ratelimit"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/go-chi/chi/v5"
)

func newRouter(
	api *APIServer,
	authHandler *auth.Handler,
	sessionService *auth.SessionService,
	accessTokenService *auth.AccessTokenService,
	trackerHandler *tracker.Handler,
	reminderHandler *tracker.ReminderHandler,
	projectHandler *tracker.ProjectHandler,
	companyHandler *tracker.CompanyHandler,
	idempotencyService *idempotency.Service,
	loginLimiter *ratelimit.Limiter,
) http.Handler {
	logger := api.logger
	if logger == nil {
		logger = slog.Default()
	}
	metrics := api.metrics
	if metrics == nil {
		metrics = observability.NewMetrics()
	}

	router := chi.NewRouter()

	// Request identity and structured logging wrap routing so every response,
	// including 404s and panics, carries the same request id.
	router.Use(observability.RequestID)
	router.Use(observability.RequestLogger(logger))
	router.Use(metrics.Middleware)
	router.Use(observability.Recoverer(logger))

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		apiresponse.WriteError(
			w,
			r,
			http.StatusNotFound,
			apiresponse.CodeNotFound,
			"route not found",
		)
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		apiresponse.WriteError(
			w,
			r,
			http.StatusMethodNotAllowed,
			apiresponse.CodeMethodNotAllowed,
			"method not allowed",
		)
	})

	// Public authentication routes.
	router.Route("/api/v1/auth", func(r chi.Router) {
		r.With(ratelimit.Middleware(
			loginLimiter,
			func(r *http.Request) string { return "login:" + ratelimit.ClientIP(r) },
		)).Post("/login", authHandler.Login)
		r.Post("/register", authHandler.Register)
	})

	// Session-authenticated routes.
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.AuthMiddleware(sessionService, next)
		})
		r.Use(idempotency.Middleware(idempotencyService))
		r.Use(csrf.Middleware())

		r.Post("/api/v1/auth/logout", authHandler.Logout)

		r.Get("/api/v1/auth/sessions", authHandler.ListSessions)
		r.Delete("/api/v1/auth/sessions/{sessionID}", authHandler.RevokeSession)

		r.Post("/api/v1/auth/tokens", authHandler.CreateAccessToken)
		r.Get("/api/v1/auth/tokens", authHandler.ListAccessTokens)
		r.Delete("/api/v1/auth/tokens/{tokenID}", authHandler.RevokeAccessToken)
	})

	// Profile routes: session or personal access token authentication.
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.AuthOrAccessTokenMiddleware(
				sessionService,
				accessTokenService,
				next,
			)
		})

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("profile:read", next)
		}).Get("/api/v1/me", authHandler.GetProfile)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("profile:write", next)
		}).Patch("/api/v1/me", authHandler.UpdateProfile)
	})

	// Tracker routes: session or personal access token authentication.
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.AuthOrAccessTokenMiddleware(
				sessionService,
				accessTokenService,
				next,
			)
		})
		r.Use(idempotency.Middleware(idempotencyService))

		// Dashboard.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("dashboard:read", next)
		}).Get("/api/v1/dashboard", trackerHandler.GetDashboard)

		// Agenda.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("agenda:read", next)
		}).Get("/api/v1/agenda", trackerHandler.ListAgenda)

		// Insights.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("insights:read", next)
		}).Get("/api/v1/insights/funnel", trackerHandler.GetFunnel)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("insights:read", next)
		}).Get("/api/v1/insights/heatmap", trackerHandler.GetHeatmap)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("insights:read", next)
		}).Get("/api/v1/insights/time-in-stage", trackerHandler.GetTimeInStage)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("insights:read", next)
		}).Get("/api/v1/insights/streaks", trackerHandler.GetStreaks)

		// Applications.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:read", next)
		}).Get("/api/v1/applications", trackerHandler.ListApplications)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:read", next)
		}).Get("/api/v1/applications/{applicationID}", trackerHandler.GetApplication)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:write", next)
		}).Post("/api/v1/applications", trackerHandler.CreateApplication)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:write", next)
		}).Patch("/api/v1/applications/{applicationID}", trackerHandler.UpdateApplication)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:write", next)
		}).Delete("/api/v1/applications/{applicationID}", trackerHandler.ArchiveApplication)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("applications:write", next)
		}).Post(
			"/api/v1/applications/{applicationID}/events",
			trackerHandler.CreateApplicationEvent,
		)

		// Tasks.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("tasks:read", next)
		}).Get("/api/v1/tasks", trackerHandler.ListTasks)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("tasks:read", next)
		}).Get("/api/v1/tasks/{taskID}", trackerHandler.GetTask)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("tasks:write", next)
		}).Post("/api/v1/tasks", trackerHandler.CreateTask)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("tasks:write", next)
		}).Patch("/api/v1/tasks/{taskID}", trackerHandler.UpdateTask)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("tasks:write", next)
		}).Delete("/api/v1/tasks/{taskID}", trackerHandler.ArchiveTask)

		// Activities.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("activities:read", next)
		}).Get("/api/v1/activities", trackerHandler.ListActivities)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("activities:read", next)
		}).Get("/api/v1/activities/{activityID}", trackerHandler.GetActivity)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("activities:write", next)
		}).Post("/api/v1/activities", trackerHandler.CreateActivity)

		// Companies.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("companies:read", next)
		}).Get("/api/v1/companies", companyHandler.ListCompanies)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("companies:read", next)
		}).Get("/api/v1/companies/{companyID}", companyHandler.GetCompany)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("companies:write", next)
		}).Post("/api/v1/companies", companyHandler.CreateCompany)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("companies:write", next)
		}).Patch("/api/v1/companies/{companyID}", companyHandler.UpdateCompany)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("companies:write", next)
		}).Delete("/api/v1/companies/{companyID}", companyHandler.ArchiveCompany)

		// Projects.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("projects:read", next)
		}).Get("/api/v1/projects", projectHandler.ListProjects)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("projects:read", next)
		}).Get("/api/v1/projects/{projectID}", projectHandler.GetProject)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("projects:write", next)
		}).Post("/api/v1/projects", projectHandler.CreateProject)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("projects:write", next)
		}).Patch("/api/v1/projects/{projectID}", projectHandler.UpdateProject)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("projects:write", next)
		}).Delete("/api/v1/projects/{projectID}", projectHandler.ArchiveProject)

		// Reminders.
		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:read", next)
		}).Get("/api/v1/reminders", reminderHandler.ListReminders)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:read", next)
		}).Get("/api/v1/reminders/{reminderID}", reminderHandler.GetReminder)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:write", next)
		}).Post(
			"/api/v1/applications/{applicationID}/reminders",
			reminderHandler.ScheduleForApplication,
		)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:write", next)
		}).Post(
			"/api/v1/tasks/{taskID}/reminders",
			reminderHandler.ScheduleForTask,
		)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:write", next)
		}).Patch(
			"/api/v1/reminders/{reminderID}",
			reminderHandler.AcknowledgeReminder,
		)

		r.With(func(next http.Handler) http.Handler {
			return auth.RequireScope("reminders:write", next)
		}).Delete(
			"/api/v1/reminders/{reminderID}",
			reminderHandler.CancelReminder,
		)

	})

	// Health and metrics. Metrics are intentionally unauthenticated but should
	// only be reachable from the internal network.
	healthHandler := observability.NewHealthHandler(api.ready, logger)
	router.Get("/health", healthHandler.Ready)
	router.Get("/health/live", healthHandler.Live)
	router.Get("/health/ready", healthHandler.Ready)
	router.Handle("/metrics", metrics.Handler())

	return router
}
