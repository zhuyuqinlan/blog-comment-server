package service

import (
	"database/sql"
	"fmt"
)

type ArticleService struct {
	db *sql.DB
}

func NewArticleService(db *sql.DB) *ArticleService {
	return &ArticleService{db: db}
}

// Ensure 确保文章记录存在（幂等）
func (s *ArticleService) Ensure(id, title string) error {
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO articles (id, title) VALUES (?, ?)`,
		id, title,
	)
	if err != nil {
		return fmt.Errorf("ensure article: %w", err)
	}
	return nil
}
