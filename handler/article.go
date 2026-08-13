package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zhuyuqinlan/blog-comment-server/model"
	"github.com/zhuyuqinlan/blog-comment-server/service"
)

type ArticleHandler struct {
	svc *service.ArticleService
}

func NewArticleHandler(svc *service.ArticleService) *ArticleHandler {
	return &ArticleHandler{svc: svc}
}

// CreateArticle POST /api/articles
func (h *ArticleHandler) CreateArticle(w http.ResponseWriter, r *http.Request) {
	var req model.CreateArticleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONMsg(w, http.StatusBadRequest, "请求格式错误")
		return
	}

	if req.ID == "" {
		writeJSONMsg(w, http.StatusBadRequest, "缺少文章 ID")
		return
	}

	if err := h.svc.Ensure(req.ID, req.Title); err != nil {
		writeJSONMsg(w, http.StatusInternalServerError, "创建文章记录失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
