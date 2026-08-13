package main

import (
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
	// 加载配置
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config.json"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// 初始化日志
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	// 确保数据目录存在
	if err := os.MkdirAll("data", 0755); err != nil {
		slog.Error("failed to create data directory", "error", err)
		os.Exit(1)
	}

	// 初始化数据库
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

	// 初始化服务
	articleSvc := service.NewArticleService(database)
	commentSvc := service.NewCommentService(database)
	captchaStore := captcha.NewStore(cfg.Captcha.ExpireSeconds)
	rateLimiter := service.NewRateLimiter(cfg.RateLimit.PerMinute, cfg.RateLimit.Enabled)

	// 初始化 API Key
	apiKey, err := service.GetOrCreateAPIKey(database)
	if err != nil {
		slog.Error("failed to init api key", "error", err)
		os.Exit(1)
	}

	// 初始化 handlers
	articleH := handler.NewArticleHandler(articleSvc)
	commentH := handler.NewCommentHandler(commentSvc, captchaStore, rateLimiter)

	// 构建路由
	r := chi.NewRouter()

	// 中间件
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(middleware.CORS(cfg.CORS.AllowedOrigins))
	r.Use(middleware.JSON)

	// API 路由
	r.Route("/api", func(r chi.Router) {
		// 验证码
		r.Get("/captcha", commentH.GetCaptcha)

		// 评论
		r.Get("/comments", commentH.ListComments)
		r.Post("/comments", commentH.CreateComment)

		// 文章（需要 API Key）
		r.With(middleware.APIKey(apiKey)).Post("/articles", articleH.CreateArticle)

		// 管理（删除评论）
		r.Delete("/admin/comments/{id}", func(w http.ResponseWriter, r *http.Request) {
			commentH.DeleteComment(w, r, cfg.AdminToken)
		})
	})

	// 健康检查
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	// 优雅关闭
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
