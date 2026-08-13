package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/zhuyuqinlan/blog-comment-server/captcha"
	"github.com/zhuyuqinlan/blog-comment-server/model"
	"github.com/zhuyuqinlan/blog-comment-server/service"
)

type CommentHandler struct {
	svc         *service.CommentService
	captcha     *captcha.Store
	rateLimiter *service.RateLimiter
}

func NewCommentHandler(svc *service.CommentService, cs *captcha.Store, rl *service.RateLimiter) *CommentHandler {
	return &CommentHandler{svc: svc, captcha: cs, rateLimiter: rl}
}

// GetCaptcha GET /api/captcha
func (h *CommentHandler) GetCaptcha(w http.ResponseWriter, r *http.Request) {
	id, question, _ := h.captcha.Generate()
	img, err := captcha.DrawImage(question)
	if err != nil {
		writeJSONMsg(w, http.StatusInternalServerError, "验证码生成失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	writeJSON(w, http.StatusOK, map[string]string{
		"captcha_id": id,
		"image":      img,
	})
}

// ListComments GET /api/comments?article_id=xxx
func (h *CommentHandler) ListComments(w http.ResponseWriter, r *http.Request) {
	articleID := r.URL.Query().Get("article_id")
	if articleID == "" {
		writeJSONMsg(w, http.StatusBadRequest, "缺少 article_id 参数")
		return
	}

	comments, total, err := h.svc.GetByArticle(articleID)
	if err != nil {
		writeJSONMsg(w, http.StatusInternalServerError, "查询评论失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"article_id": articleID,
		"total":      total,
		"comments":   comments,
	})
}

// CreateComment POST /api/comments
func (h *CommentHandler) CreateComment(w http.ResponseWriter, r *http.Request) {
	ip := r.RemoteAddr
	if !h.rateLimiter.Allow(ip) {
		writeJSONMsg(w, http.StatusTooManyRequests, "评论太频繁，请稍后再试")
		return
	}

	var req model.CreateCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONMsg(w, http.StatusBadRequest, "请求格式错误")
		return
	}

	if !h.captcha.Verify(req.CaptchaID, normalizeCaptchaCode(req.CaptchaCode)) {
		writeJSONMsg(w, http.StatusBadRequest, "验证码错误或已过期")
		return
	}

	comment, err := h.svc.Create(&req, ip)
	if err != nil {
		writeJSONMsg(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, comment)
}

// DeleteComment DELETE /api/admin/comments/{id}?token=xxx
func (h *CommentHandler) DeleteComment(w http.ResponseWriter, r *http.Request, adminToken string) {
	token := r.URL.Query().Get("token")
	if token == "" || token != adminToken {
		writeJSONMsg(w, http.StatusForbidden, "无权限")
		return
	}

	idStr := strings.TrimPrefix(r.URL.Path, "/api/admin/comments/")
	idStr = strings.Trim(idStr, "/")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeJSONMsg(w, http.StatusBadRequest, "无效的评论 ID")
		return
	}

	if err := h.svc.Delete(id); err != nil {
		writeJSONMsg(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
