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

// SyncArticles POST /api/articles
func (h *ArticleHandler) SyncArticles(w http.ResponseWriter, r *http.Request) {
	var req []model.ArticleSyncItem
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONMsg(w, http.StatusBadRequest, "请求格式错误")
		return
	}

	for _, item := range req {
		if item.ID == "" {
			writeJSONMsg(w, http.StatusBadRequest, "缺少文章 ID")
			return
		}
	}

	if err := h.svc.ReplaceAll(req); err != nil {
		writeJSONMsg(w, http.StatusInternalServerError, "同步文章失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
