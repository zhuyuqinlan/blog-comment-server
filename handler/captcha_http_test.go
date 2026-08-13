package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/zhuyuqinlan/blog-comment-server/captcha"
	"github.com/zhuyuqinlan/blog-comment-server/db"
	"github.com/zhuyuqinlan/blog-comment-server/middleware"
	"github.com/zhuyuqinlan/blog-comment-server/model"
	"github.com/zhuyuqinlan/blog-comment-server/service"
)

func buildTestRouter(t *testing.T) (chi.Router, *captcha.Store) {
	t.Helper()

	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	commentSvc := service.NewCommentService(database)
	articleSvc := service.NewArticleService(database)
	store := captcha.NewStore(300)
	rl := service.NewRateLimiter(100, false)

	if err := articleSvc.ReplaceAll([]model.ArticleSyncItem{{ID: "test-article", Title: "Test Article"}}); err != nil {
		t.Fatalf("ensure test article: %v", err)
	}

	h := NewCommentHandler(commentSvc, store, rl)

	apiKey, _ := service.GetOrCreateAPIKey(database)

	r := chi.NewRouter()
	r.Route("/api", func(r chi.Router) {
		r.Get("/captcha", h.GetCaptcha)
		r.Post("/comments", h.CreateComment)
		r.With(middleware.APIKey(apiKey)).Delete("/comments/{id}", func(w http.ResponseWriter, r *http.Request) {
			h.DeleteComment(w, r, apiKey)
		})
	})
	return r, store
}

func parseResp(t *testing.T, body []byte) Response {
	t.Helper()
	var resp Response
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("parse resp: %v, body=%s", err, body)
	}
	return resp
}

// 核心回归测试：GET 验证码 -> 用正确答案提交 -> 必须成功
func TestCorrectCaptchaSucceedsEndToEnd(t *testing.T) {
	r, store := buildTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/api/captcha", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("get captcha: expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	resp := parseResp(t, w.Body.Bytes())
	if resp.Code != http.StatusOK {
		t.Fatalf("get captcha: expected code 200, got %d msg=%s", resp.Code, resp.Msg)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("captcha data type unexpected: %T", resp.Data)
	}
	captchaID, _ := data["captcha_id"].(string)
	if captchaID == "" {
		t.Fatal("captcha_id empty")
	}

	knownID, question, knownAnswer := store.Generate()
	t.Logf("known captcha: id=%s q=%q answer=%s", knownID[:8], question, knownAnswer)

	body, _ := json.Marshal(model.CreateCommentRequest{
		ArticleID:   "test-article",
		Name:        "张三",
		Email:       "zhangsan@example.com",
		Content:     "这是一条测试评论,用于验证验证码流程正确。",
		CaptchaID:   knownID,
		CaptchaCode: knownAnswer,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/comments", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusCreated {
		t.Fatalf("submit with CORRECT captcha: expected 201, got %d body=%s", w2.Code, w2.Body.String())
	}
	resp2 := parseResp(t, w2.Body.Bytes())
	if resp2.Code != http.StatusCreated {
		t.Fatalf("submit captcha: expected code 201, got %d msg=%s", resp2.Code, resp2.Msg)
	}
	_ = captchaID
	t.Log("correct captcha accepted -> 201 OK")
}

// 错误答案必须被拒绝
func TestWrongCaptchaRejected(t *testing.T) {
	r, store := buildTestRouter(t)
	knownID, _, _ := store.Generate()

	body, _ := json.Marshal(model.CreateCommentRequest{
		ArticleID:   "test-article",
		Name:        "张三",
		Content:     "这是一条测试评论。",
		CaptchaID:   knownID,
		CaptchaCode: "999999",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/comments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("wrong captcha: expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	resp := parseResp(t, w.Body.Bytes())
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("wrong captcha: expected code 400, got %d msg=%s", resp.Code, resp.Msg)
	}
}

// 过期验证码必须被拒绝
func TestExpiredCaptchaRejected(t *testing.T) {
	r, store := buildTestRouter(t)
	knownID, _, knownAnswer := store.Generate()

	shortStore := captcha.NewStore(-1)
	expID, _, expAnswer := shortStore.Generate()

	body, _ := json.Marshal(model.CreateCommentRequest{
		ArticleID:   "test-article",
		Name:        "张三",
		Content:     "这是一条测试评论。",
		CaptchaID:   expID,
		CaptchaCode: expAnswer,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/comments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expired captcha: expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	resp := parseResp(t, w.Body.Bytes())
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expired captcha: expected code 400, got %d msg=%s", resp.Code, resp.Msg)
	}

	body2, _ := json.Marshal(model.CreateCommentRequest{
		ArticleID:   "test-article",
		Name:        "张三",
		Content:     "另一条测试评论。",
		CaptchaID:   knownID,
		CaptchaCode: knownAnswer,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/comments", bytes.NewReader(body2))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusCreated {
		t.Fatalf("valid captcha after expired-test: expected 201, got %d body=%s", w2.Code, w2.Body.String())
	}
	resp2 := parseResp(t, w2.Body.Bytes())
	if resp2.Code != http.StatusCreated {
		t.Fatalf("valid captcha: expected code 201, got %d msg=%s", resp2.Code, resp2.Msg)
	}
}
