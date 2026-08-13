package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/zhuyuqinlan/blog-comment-server/captcha"
	"github.com/zhuyuqinlan/blog-comment-server/config"
	"github.com/zhuyuqinlan/blog-comment-server/db"
	"github.com/zhuyuqinlan/blog-comment-server/handler"
	"github.com/zhuyuqinlan/blog-comment-server/middleware"
	"github.com/zhuyuqinlan/blog-comment-server/service"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config.json"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	if err := os.MkdirAll("data", 0755); err != nil {
		slog.Error("failed to create data directory", "error", err)
		os.Exit(1)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		slog.Error("failed to migrate database", "error", err)
		os.Exit(1)
	}

	articleSvc := service.NewArticleService(database)
	commentSvc := service.NewCommentService(database)
	captchaStore := captcha.NewStore(cfg.Captcha.ExpireSeconds)
	rateLimiter := service.NewRateLimiter(cfg.RateLimit.PerMinute, cfg.RateLimit.Enabled)

	apiKey, err := service.GetOrCreateAPIKey(database)
	if err != nil {
		slog.Error("failed to init api key", "error", err)
		os.Exit(1)
	}

	articleH := handler.NewArticleHandler(articleSvc)
	commentH := handler.NewCommentHandler(commentSvc, captchaStore, rateLimiter)

	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(middleware.CORS(cfg.CORS.AllowedOrigins))
	r.Use(middleware.JSON)

	r.Route("/api", func(r chi.Router) {
		r.Get("/captcha", commentH.GetCaptcha)

		r.Get("/comments", commentH.ListComments)
		r.Post("/comments", commentH.CreateComment)

		r.Get("/config", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"api_key": apiKey})
		})

		r.With(middleware.APIKey(apiKey)).Post("/articles", articleH.SyncArticles)
		r.With(middleware.APIKey(apiKey)).Delete("/comments/{id}", func(w http.ResponseWriter, r *http.Request) {
			commentH.DeleteComment(w, r, apiKey)
		})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("shutting down...")
		database.Close()
		os.Exit(0)
	}()

	addr := fmt.Sprintf(":%d", cfg.Port)
	slog.Info("server starting", "addr", addr, "config", cfgPath)
	if err := http.ListenAndServe(addr, r); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
