package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/honeycombio/otel-config-go/otelconfig"
	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/adapters/llm"
	"github.com/mr-flannery/go-recipe-book/src/adapters/mail"
	"github.com/mr-flannery/go-recipe-book/src/adapters/postgres"
	"github.com/mr-flannery/go-recipe-book/src/adapters/web"
	"github.com/mr-flannery/go-recipe-book/src/adapters/worker"
	"github.com/mr-flannery/go-recipe-book/src/adapters/youtube"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/db"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/handlers"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/middleware"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
	"github.com/mr-flannery/go-recipe-book/src/utils"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	// Must stay below RAILWAY_DEPLOYMENT_DRAINING_SECONDS, which is set in Railway.
	// The telemetry flushes come on top of it.
	shutdownTimeout       = 20 * time.Second
	telemetryFlushTimeout = 3 * time.Second
)

func main() {
	ctx := context.Background()
	shutdownSignal, stopSignals := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	otelShutdown, err := otelconfig.ConfigureOpenTelemetry(
		otelconfig.WithServiceVersion(utils.GetCommitHash()),
		otelconfig.WithResourceAttributes(logging.ResourceAttributes()),
	)
	if err != nil {
		slog.Warn("Failed to configure OpenTelemetry, continuing without tracing", "error", err)
	} else {
		defer flushTelemetry(func(context.Context) error {
			otelShutdown()
			return nil
		})
		slog.Info("OpenTelemetry configured")
	}

	logShutdown, err := logging.InitOTLPLogging(ctx)
	if err != nil {
		slog.Warn("Failed to configure OTLP log exporter, continuing with stdout only", "error", err)
	} else {
		defer flushTelemetry(logShutdown)
	}

	addr := ":8080"
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}
	slog.Info("Starting server", "address", addr)
	slog.Info("Loading configuration...")
	config := config.GetConfig()

	slog.Info("Running migrations...")
	readiness := middleware.NewReadiness()
	migrationsOK := db.RunMigrations() == nil
	if !migrationsOK {
		slog.Error("Initial migrations failed, server will start in degraded mode and retry every 5 minutes")
	}

	slog.Info("Initializing database connection pool...")
	database, err := db.InitPool()
	if err != nil {
		slog.Error("Failed to initialize database pool", "error", err)
		panic(err)
	}
	defer db.ClosePool()

	recipeRepository := postgres.NewRecipeRepository(database)
	accountRepository := postgres.NewAccountRepository(database)
	extractionRepository := postgres.NewExtractionRepository(database)
	renderer := templates.NewRenderer(templates.Templates)

	var mailClient mail.MailClient
	if !config.SendsRealEmails() {
		slog.Warn("Emails are only logged, not sent", "environment", config.Environment.RailwayName, "mode", config.Environment.Mode)
		mailClient = mail.NewLoggingMailClient()
	} else {
		var err error
		mailClient, err = mail.NewMailClient(config.Mail.ApiKey, config.Mail.Domain)
		if err != nil {
			slog.Error("Failed to create mail client", "error", err)
			panic(err)
		}
	}

	// Stays nil without a key, because an interface with an empty cipher would not be nil.
	var apiKeyCipher accounts.KeyCipher
	if config.Api.EncryptionKey != "" {
		if len(config.Api.EncryptionKey) != 32 {
			slog.Error("API_ENCRYPTION_KEY must be exactly 32 bytes for AES-256")
			panic("API_ENCRYPTION_KEY must be exactly 32 bytes")
		}
		apiKeyCipher = utils.NewCipher([]byte(config.Api.EncryptionKey))
	}

	recipeNotifier := mail.NewRecipeNotifier(mailClient, accountRepository, config.DB.Admin.Username, utils.GetAppBaseURL())
	recipeService := recipes.NewService(recipeRepository, imaging.NewProcessor(), recipeNotifier, time.Now)
	accountService := accounts.NewService(accounts.ServiceDeps{
		Repo:          accountRepository,
		Recipes:       recipeService,
		Notifier:      mail.NewAccountNotifier(mailClient, utils.GetAppBaseURL()),
		Cipher:        apiKeyCipher,
		Now:           time.Now,
		Admin:         accounts.Contact{Username: config.DB.Admin.Username, Email: config.DB.Admin.Email},
		LegacyAPIKeys: config.Api.Keys,
	})

	isDevelopment := config.Environment.Mode == "development"
	sessionCookie := auth.NewSessionCookie(isDevelopment)

	h := &handlers.Handler{
		Recipes:       recipeService,
		Extraction:    extraction.NewService(extractionRepository, time.Now),
		Accounts:      accountService,
		SessionCookie: sessionCookie,
		Renderer:      renderer,
		Imprint:       handlers.Imprint(config.Imprint),
		ShuttingDown:  shutdownSignal.Done(),

		RunsTranslations: config.Extraction.OpenRouterAPIKey != "",
	}

	var runningWorker atomic.Pointer[worker.Worker]

	// onMigrationsReady runs the DB-dependent startup steps and flips the readiness
	// flag. Called inline if startup migrations succeeded, otherwise by the
	// background retry loop once they eventually succeed.
	var postInitOnce sync.Once
	onMigrationsReady := func() {
		postInitOnce.Do(func() {
			slog.Info("Creating seed admin account...")
			if err := accountService.EnsureAdminExists(context.Background(), config.DB.Admin.Password); err != nil {
				slog.Error("Failed to create seed admin", "error", err)
				return
			}
			if config.Tester.Password != "" || config.Tester.APIKey != "" {
				if !config.AllowsTester() {
					slog.Error("Ignoring TESTER_PASSWORD and TESTER_API_KEY, which are only meant for staging and pull requests", "environment", config.Environment.RailwayName)
				} else if err := accountService.EnsureTesterExists(context.Background(), config.Tester.Password, config.Tester.APIKey); err != nil {
					slog.Error("Failed to create tester", "error", err)
				}
			}

			go func() {
				for {
					time.Sleep(1 * time.Hour)
					if err := accountService.CleanUp(context.Background()); err != nil {
						slog.Error("Failed to clean up expired sessions and password reset tokens", "error", err)
					}
				}
			}()

			if config.Extraction.OpenRouterAPIKey != "" {
				llmClient := llm.NewClient(config.Extraction.OpenRouterAPIKey)
				extractionWorker := worker.New(worker.Config{Concurrency: 2, PollInterval: 5 * time.Second}, extraction.NewProcessor(extraction.ProcessorDeps{
					Repo:      extractionRepository,
					Recipes:   recipeService,
					Extractor: llmClient,
					Websites:  web.NewFetcher(),
					Videos:    youtube.NewSource(config.Extraction.YouTubeAPIKey),
					Users:     accountService,
					Notifier:  mail.NewExtractionNotifier(mailClient, utils.GetAppBaseURL()),
					Now:       time.Now,
				}), recipes.NewTranslationProcessor(recipeRepository, llmClient, time.Now))
				extractionWorker.Start()
				runningWorker.Store(extractionWorker)
				slog.Info("Extraction worker started")
			} else {
				slog.Warn("OPENROUTER_API_KEY not set, recipes can neither be extracted nor translated")
			}

			readiness.SetReady(true)
			slog.Info("Service is ready")
		})
	}

	if migrationsOK {
		onMigrationsReady()
	} else {
		go retryMigrationsForever(onMigrationsReady)
	}

	userContext := auth.UserContextMiddleware(accountService, sessionCookie, renderer.RenderError)
	requireAuth := auth.RequireAuth()
	requireAPIKey := auth.RequireAPIKey(accountService)
	limitLogin := middleware.LimitByClientIP(middleware.NewRateLimiter(config.RateLimits.Login), renderer)
	limitRegister := middleware.LimitByClientIP(middleware.NewRateLimiter(config.RateLimits.Register), renderer)
	limitForgotPassword := middleware.LimitByClientIP(middleware.NewRateLimiter(config.RateLimits.ForgotPassword), renderer)
	limitResetPassword := middleware.LimitByClientIP(middleware.NewRateLimiter(config.RateLimits.ResetPassword), renderer)
	limitForgotPasswordEmail := middleware.LimitByEmail(
		middleware.NewRateLimiter(config.RateLimits.ForgotPasswordEmail),
		http.HandlerFunc(h.ForgotPasswordSentHandler))

	mux := http.NewServeMux()

	staticPath := filepath.Join(utils.GetBasePath(), "src", "static")
	staticHandler := http.StripPrefix("/static/", http.FileServer(http.Dir(staticPath)))
	if isDevelopment {
		mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			staticHandler.ServeHTTP(w, r)
		}))
	} else {
		mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			staticHandler.ServeHTTP(w, r)
		}))
	}

	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(staticPath, "robots.txt"))
	})

	mux.Handle("/", userContext(http.HandlerFunc(h.HomeHandler)))

	mux.Handle("/imprint", userContext(http.HandlerFunc(h.ImprintHandler)))
	mux.Handle("/privacy", userContext(http.HandlerFunc(h.PrivacyHandler)))

	mux.Handle("GET /login", userContext(http.HandlerFunc(h.GetLoginHandler)))
	mux.Handle("POST /login",
		userContext(
			limitLogin(
				http.HandlerFunc(h.PostLoginHandler))))
	mux.HandleFunc("GET /logout", h.LogoutHandler)
	mux.Handle("GET /register", userContext(http.HandlerFunc(h.GetRegisterHandler)))
	mux.Handle("POST /register",
		userContext(
			limitRegister(
				http.HandlerFunc(h.PostRegisterHandler))))
	mux.Handle("GET /forgot-password", userContext(http.HandlerFunc(h.GetForgotPasswordHandler)))
	mux.Handle("POST /forgot-password",
		userContext(
			limitForgotPassword(
				limitForgotPasswordEmail(
					http.HandlerFunc(h.PostForgotPasswordHandler)))))
	mux.Handle("GET /reset-password", userContext(http.HandlerFunc(h.GetResetPasswordHandler)))
	mux.Handle("POST /reset-password",
		userContext(
			limitResetPassword(
				http.HandlerFunc(h.PostResetPasswordHandler))))

	mux.Handle("GET /account",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountSettingsHandler))))
	mux.Handle("GET /account/api-keys",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountAPIKeysHandler))))
	mux.Handle("GET /account/export",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountExportHandler))))
	mux.Handle("GET /account/export/download",
		userContext(
			requireAuth(
				http.HandlerFunc(h.ExportUserDataHandler))))
	mux.Handle("GET /account/delete",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountDeleteHandler))))
	mux.Handle("POST /account/delete",
		userContext(
			requireAuth(
				http.HandlerFunc(h.DeleteOwnAccountHandler))))
	mux.Handle("POST /account/api-keys",
		userContext(
			requireAuth(
				http.HandlerFunc(h.CreateAPIKeyHandler))))
	mux.Handle("DELETE /account/api-keys/{id}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.DeleteAPIKeyHandler))))
	mux.Handle("GET /account/theme",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetThemeSettingsHandler))))
	mux.Handle("POST /account/theme",
		userContext(
			requireAuth(
				http.HandlerFunc(h.SetThemeHandler))))
	mux.Handle("POST /account/language",
		userContext(
			requireAuth(
				http.HandlerFunc(h.SetLanguageHandler))))
	mux.Handle("GET /account/jobs",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountJobsHandler))))
	mux.Handle("GET /account/jobs/{id}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAccountJobDetailHandler))))
	mux.Handle("POST /account/jobs/{id}/feedback",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostJobFeedbackHandler))))
	mux.Handle("POST /account/jobs/{id}/retry",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostJobRetryHandler))))
	mux.Handle("GET /account/jobs/{id}/ws",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetJobStatusSSEHandler))))

	mux.Handle("GET /extract",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetExtractHandler))))
	mux.Handle("POST /extract/website",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostExtractWebsiteHandler))))
	mux.Handle("POST /extract/video",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostExtractVideoHandler))))
	mux.Handle("POST /extract/image",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostExtractImageHandler))))

	requireAdminAuth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !auth.IsUserAdmin(r.Context()) {
				renderer.RenderError(w, r, http.StatusNotFound, i18n.T(r.Context(), "Page not found."))
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	mux.Handle("GET /admin",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetAdminIndexHandler)))))
	mux.Handle("GET /admin/registrations",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetRegistrationsHandler)))))
	mux.Handle("POST /admin/registrations/{id}/approve",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.ApproveRegistrationHandler)))))
	mux.Handle("POST /admin/registrations/{id}/deny",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.DenyRegistrationHandler)))))
	mux.Handle("GET /admin/users",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetUsersHandler)))))
	mux.Handle("DELETE /admin/users/{id}",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.DeleteUserHandler)))))
	mux.Handle("GET /admin/jobs",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetAdminJobsHandler)))))
	mux.Handle("GET /admin/translations",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetAdminTranslationsHandler)))))
	mux.Handle("GET /admin/translations/{id}/{language}",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetAdminTranslationHandler)))))
	mux.Handle("POST /admin/translations/{id}/{language}/retry",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.RetryTranslationHandler)))))
	mux.Handle("GET /admin/feedback",
		userContext(
			requireAuth(
				requireAdminAuth(
					http.HandlerFunc(h.GetAdminFeedbackHandler)))))

	mux.Handle("GET /recipes/create",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetCreateRecipeHandler))))
	mux.Handle("POST /recipes/create",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostCreateRecipeHandler))))
	mux.Handle("GET /recipes/{id}/update",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetUpdateRecipeHandler))))
	mux.Handle("POST /recipes/{id}/update",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostUpdateRecipeHandler))))
	mux.Handle("DELETE /recipes/{id}/delete",
		userContext(
			requireAuth(
				http.HandlerFunc(h.DeleteRecipeHandler))))
	mux.Handle("GET /recipes",
		userContext(
			http.HandlerFunc(h.ListRecipesHandler)))
	mux.Handle("GET /recipes/random",
		userContext(
			http.HandlerFunc(h.RandomRecipeHandler)))
	mux.Handle("POST /recipes/filter",
		userContext(
			http.HandlerFunc(h.FilterRecipesHTMXHandler)))
	mux.Handle("POST /api/preferences/page-size",
		userContext(
			requireAuth(
				http.HandlerFunc(h.SetPageSizeHandler))))
	mux.Handle("POST /api/preferences/view-mode",
		userContext(
			requireAuth(
				http.HandlerFunc(h.SetViewModeHandler))))

	mux.Handle("GET /recipes/{id}",
		userContext(
			http.HandlerFunc(h.ViewRecipeHandler)))

	mux.Handle("POST /recipes/{id}/units",
		userContext(
			http.HandlerFunc(h.SetRecipeUnitsHandler)))
	mux.Handle("GET /recipes/{id}/translations/{language}",
		userContext(
			http.HandlerFunc(h.GetTranslationStatusHandler)))
	mux.Handle("POST /recipes/{id}/translations/{language}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.RequestTranslationHandler))))
	mux.Handle("GET /recipes/{id}/translations/{language}/update",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetUpdateTranslationHandler))))
	mux.Handle("POST /recipes/{id}/translations/{language}/update",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostUpdateTranslationHandler))))

	mux.Handle("GET /recipes/{id}/propose",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetProposeHandler))))
	mux.Handle("POST /recipes/{id}/propose",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostProposeHandler))))
	mux.Handle("GET /recipes/{id}/translations/{language}/propose",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetProposeHandler))))
	mux.Handle("POST /recipes/{id}/translations/{language}/propose",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostProposeHandler))))
	mux.Handle("GET /proposals",
		userContext(
			requireAuth(
				http.HandlerFunc(h.ListProposalsHandler))))
	mux.Handle("GET /proposals/own",
		userContext(
			requireAuth(
				http.HandlerFunc(h.ListOwnProposalsHandler))))
	mux.Handle("GET /proposals/{id}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.ViewProposalHandler))))
	mux.Handle("GET /proposals/{id}/image",
		userContext(
			requireAuth(
				http.HandlerFunc(h.ProposalImageHandler))))
	mux.Handle("GET /proposals/{id}/accept",
		userContext(
			requireAuth(
				http.HandlerFunc(h.GetAcceptProposalHandler))))
	mux.Handle("POST /proposals/{id}/accept",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PostAcceptProposalHandler))))
	mux.Handle("POST /proposals/{id}/reject",
		userContext(
			requireAuth(
				http.HandlerFunc(h.RejectProposalHandler))))
	mux.Handle("POST /proposals/{id}/withdraw",
		userContext(
			requireAuth(
				http.HandlerFunc(h.WithdrawProposalHandler))))

	mux.Handle("GET /recipes/{id}/image",
		userContext(
			http.HandlerFunc(h.RecipeImageHandler)))

	mux.Handle("POST /recipes/{id}/comments/htmx",
		userContext(
			requireAuth(
				http.HandlerFunc(h.CommentHTMXHandler))))

	mux.Handle("PUT /comments/{id}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.UpdateCommentHandler))))

	mux.Handle("DELETE /comments/{id}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.DeleteCommentHandler))))

	mux.HandleFunc("GET /api/tags/search", h.SearchTagsHandler)
	mux.Handle("GET /api/tags/user/search",
		userContext(
			requireAuth(
				http.HandlerFunc(h.SearchUserTagsHandler))))
	mux.Handle("POST /recipes/{id}/tags",
		userContext(
			requireAuth(
				http.HandlerFunc(h.AddTagToRecipeHandler))))
	mux.Handle("DELETE /recipes/{id}/tags/{tagId}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.RemoveTagFromRecipeHandler))))
	mux.Handle("POST /recipes/{id}/user-tags",
		userContext(
			requireAuth(
				http.HandlerFunc(h.AddUserTagToRecipeHandler))))
	mux.Handle("DELETE /user-tags/{tagId}",
		userContext(
			requireAuth(
				http.HandlerFunc(h.RemoveUserTagHandler))))

	mux.HandleFunc("GET /api/health", handlers.APIHealthHandlerWithReadiness(readiness))
	mux.Handle("POST /api/recipe/upload",
		requireAPIKey(
			http.HandlerFunc(h.APICreateRecipeHandler)))
	mux.Handle("GET /api/ingredients/search",
		userContext(
			requireAuth(
				http.HandlerFunc(h.APISearchIngredientsHandler))))
	mux.Handle("POST /ingredients/preview",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PreviewIngredientsHandler))))
	mux.Handle("POST /instructions/preview",
		userContext(
			requireAuth(
				http.HandlerFunc(h.PreviewInstructionsHandler))))
	mux.Handle("GET /api/recipes/search",
		userContext(
			requireAuth(
				http.HandlerFunc(h.APISearchRecipesHandler))))

	slog.Info("Ready to serve!")

	blockCrossOrigin := middleware.BlockCrossOrigin(renderer)
	handler := otelhttp.NewHandler(middleware.WideEventMiddleware(middleware.SecurityHeaders(middleware.Gzip(readiness.Gate(i18n.Middleware(blockCrossOrigin(mux)))))), "recipe-book")
	server := &http.Server{
		Addr:    addr,
		Handler: handler,
		// No ReadTimeout or WriteTimeout: they would cut off job status event streams.
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()

	select {
	case err := <-serverErr:
		slog.Error("Server failed", "error", err)
		return
	case <-shutdownSignal.Done():
	}

	// A second signal terminates immediately.
	stopSignals()
	shutDown(server, runningWorker.Load())
}

// flushTelemetry gives up after a timeout, because exporters keep retrying while
// their endpoint is unreachable, and the trace exporter doesn't accept a deadline.
func flushTelemetry(flush func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), telemetryFlushTimeout)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- flush(ctx) }()

	select {
	case err := <-done:
		if err != nil {
			slog.Warn("Failed to flush telemetry", "error", err)
		}
	case <-ctx.Done():
		slog.Warn("Gave up flushing telemetry", "timeout", telemetryFlushTimeout.String())
	}
}

func shutDown(server *http.Server, extractionWorker *worker.Worker) {
	slog.Info("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	var wg sync.WaitGroup
	if extractionWorker != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			extractionWorker.Stop(ctx)
		}()
	}
	if err := server.Shutdown(ctx); err != nil {
		slog.Error("Failed to finish open requests before shutdown", "error", err)
	}
	wg.Wait()
	slog.Info("Shutdown complete")
}

// retryMigrationsForever keeps trying to apply migrations every 5 minutes until
// it succeeds, at which point it calls onReady. Used when the initial startup
// migration loop exhausted its retries — instead of crashing, the server keeps
// running in a degraded (503) state and recovers as soon as the database
// becomes reachable.
func retryMigrationsForever(onReady func()) {
	const interval = 5 * time.Minute
	for {
		time.Sleep(interval)
		slog.Error("Retrying database migrations after earlier failure")
		if err := db.RunMigrations(); err != nil {
			slog.Error("Background migration retry failed, will try again", "error", err, "next_retry", interval.String())
			continue
		}
		slog.Info("Background migration retry succeeded, marking service ready")
		onReady()
		return
	}
}
