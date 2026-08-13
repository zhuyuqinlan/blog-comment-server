package model

import "time"

// Article 文章记录
type Article struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// Comment 评论
type Comment struct {
	ID        int64      `json:"id"`
	ArticleID string     `json:"article_id"`
	ParentID  *int64     `json:"parent_id"`  // nil = 顶层评论
	Name      string     `json:"name"`
	EmailMD5  string     `json:"email_md5"`  // 邮箱 MD5，用于 Gravatar
	Content   string     `json:"content"`
	Website   string     `json:"website"`
	CreatedAt time.Time  `json:"created_at"`
	Replies   []*Comment `json:"replies"`    // 子回复
}

// CommentNode 用于构建评论树的中间结构
type CommentNode struct {
	Comment  *Comment
	Children []*CommentNode
}

// CreateCommentRequest 发表评论请求
type CreateCommentRequest struct {
	ArticleID   string `json:"article_id"`
	ParentID    *int64 `json:"parent_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Content     string `json:"content"`
	Website     string `json:"website"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

// CreateArticleRequest 创建文章请求
type CreateArticleRequest struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// SyncArticlesRequest 批量同步文章请求
type SyncArticlesRequest []ArticleSyncItem

// ArticleSyncItem 文章同步项
type ArticleSyncItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
