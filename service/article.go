package service

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/zhuyuqinlan/blog-comment-server/model"
)

type ArticleService struct {
	db *sql.DB
}

func NewArticleService(db *sql.DB) *ArticleService {
	return &ArticleService{db: db}
}

// ReplaceAll 整表替换文章列表，删除悬空评论
func (s *ArticleService) ReplaceAll(articles []model.ArticleSyncItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if len(articles) == 0 {
		if _, err := tx.Exec(`DELETE FROM comments`); err != nil {
			return fmt.Errorf("delete all comments: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM articles`); err != nil {
			return fmt.Errorf("delete all articles: %w", err)
		}
		return tx.Commit()
	}

	ids := make([]string, len(articles))
	for i, a := range articles {
		ids[i] = a.ID
	}

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	inClause := strings.Join(placeholders, ",")

	if _, err := tx.Exec(
		fmt.Sprintf(`DELETE FROM comments WHERE article_id NOT IN (%s)`, inClause),
		args...,
	); err != nil {
		return fmt.Errorf("delete orphan comments: %w", err)
	}

	if _, err := tx.Exec(
		fmt.Sprintf(`DELETE FROM articles WHERE id NOT IN (%s)`, inClause),
		args...,
	); err != nil {
		return fmt.Errorf("delete orphan articles: %w", err)
	}

	for _, a := range articles {
		if _, err := tx.Exec(
			`INSERT INTO articles (id, title) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET title = excluded.title`,
			a.ID, a.Title,
		); err != nil {
			return fmt.Errorf("upsert article %s: %w", a.ID, err)
		}
	}

	return tx.Commit()
}
