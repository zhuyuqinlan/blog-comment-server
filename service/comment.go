package service

import (
	"crypto/md5"
	cryptorand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"time"

	"github.com/zhuyuqinlan/blog-comment-server/model"
)

// anonymousNames 匿名评论自动生成的中文昵称候选池
var anonymousNames = []string{
	"匿名访客",
	"匆匆过客",
	"天涯旅人",
	"无名过客",
	"清风过客",
	"山野闲人",
	"青衫客",
	"竹里人",
	"云中客",
	"南风知意",
	"踏雪无痕",
	"闲云野鹤",
	"暮雨行人",
	"一盏清茶",
	"半卷诗书",
	"观澜客",
}

// generateAnonymousName 生成随机中文匿名昵称，附带短 UUID 用于区分
func generateAnonymousName() string {
	shortID := make([]byte, 4)
	if _, err := cryptorand.Read(shortID); err != nil {
		return anonymousNames[0]
	}
	return fmt.Sprintf("%s %s", anonymousNames[rand.Intn(len(anonymousNames))], hex.EncodeToString(shortID))
}

type CommentService struct {
	db *sql.DB
}

func NewCommentService(db *sql.DB) *CommentService {
	return &CommentService{db: db}
}

// GetByArticle 获取文章的所有评论（组装为树形）
func (s *CommentService) GetByArticle(articleID string) ([]*model.Comment, int, error) {
	rows, err := s.db.Query(
		`SELECT id, article_id, parent_id, root_id, name, email_md5, content, website, created_at
		 FROM comments
		 WHERE article_id = ? AND is_deleted = 0
		 ORDER BY created_at ASC`,
		articleID,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query comments: %w", err)
	}
	defer rows.Close()

	nodeMap := make(map[int64]*model.CommentNode)
	var roots []*model.CommentNode

	for rows.Next() {
		var c model.Comment
		var parentID sql.NullInt64
		var rootID sql.NullInt64
		if err := rows.Scan(&c.ID, &c.ArticleID, &parentID, &rootID,
			&c.Name, &c.EmailMD5, &c.Content, &c.Website, &c.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan comment: %w", err)
		}
		if parentID.Valid {
			c.ParentID = &parentID.Int64
		}
		c.Replies = []*model.Comment{}

		node := &model.CommentNode{Comment: &c, Children: []*model.CommentNode{}}
		nodeMap[c.ID] = node

		if c.ParentID == nil || !rootID.Valid || rootID.Int64 == 0 {
			roots = append(roots, node)
		} else {
			rootNode, ok := nodeMap[rootID.Int64]
			if ok {
				rootNode.Children = append(rootNode.Children, node)
			} else {
				roots = append(roots, node)
			}
		}
	}

	comments := make([]*model.Comment, 0, len(roots))
	for _, root := range roots {
		c := *root.Comment
		for _, child := range root.Children {
			c.Replies = append(c.Replies, child.Comment)
		}
		comments = append(comments, &c)
	}

	total := len(nodeMap)
	return comments, total, nil
}

// Create 发表评论
func (s *CommentService) Create(req *model.CreateCommentRequest, ip string) (*model.Comment, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	req.Email = strings.TrimSpace(req.Email)
	req.Website = strings.TrimSpace(req.Website)

	if req.Name == "" {
		req.Name = generateAnonymousName()
	} else if len(req.Name) < 2 || len(req.Name) > 50 {
		return nil, fmt.Errorf("名称长度需要在 2-50 个字符之间")
	}
	if len(req.Content) < 1 || len(req.Content) > 2000 {
		return nil, fmt.Errorf("评论内容长度需要在 1-2000 个字符之间")
	}
	if req.Email != "" && !strings.Contains(req.Email, "@") {
		return nil, fmt.Errorf("邮箱格式不正确")
	}

	emailMD5 := ""
	if req.Email != "" {
		h := md5.Sum([]byte(strings.ToLower(req.Email)))
		emailMD5 = hex.EncodeToString(h[:])
	}

	var articleID string
	err := s.db.QueryRow(`SELECT id FROM articles WHERE id = ?`, req.ArticleID).Scan(&articleID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("文章不存在")
		}
		return nil, fmt.Errorf("query article: %w", err)
	}

	var rootID sql.NullInt64
	if req.ParentID != nil {
		var pid, rid sql.NullInt64
		err := s.db.QueryRow(`SELECT id, root_id FROM comments WHERE id = ? AND is_deleted = 0`, *req.ParentID).Scan(&pid, &rid)
		if err != nil {
			return nil, fmt.Errorf("父评论不存在")
		}
		if rid.Valid && rid.Int64 > 0 {
			rootID = rid
		} else {
			rootID = sql.NullInt64{Int64: *req.ParentID, Valid: true}
		}
	}

	now := time.Now()
	result, err := s.db.Exec(
		`INSERT INTO comments (article_id, parent_id, root_id, name, email, email_md5, content, website, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ArticleID, req.ParentID, rootID, req.Name, req.Email, emailMD5, req.Content, req.Website, now,
	)
	if err != nil {
		return nil, fmt.Errorf("insert comment: %w", err)
	}

	id, _ := result.LastInsertId()

	slog.Info("new comment", "id", id, "article", req.ArticleID, "name", req.Name, "ip", ip)

	return &model.Comment{
		ID:        id,
		ArticleID: req.ArticleID,
		ParentID:  req.ParentID,
		Name:      req.Name,
		EmailMD5:  emailMD5,
		Content:   req.Content,
		Website:   req.Website,
		CreatedAt: now,
		Replies:   []*model.Comment{},
	}, nil
}

// DeleteCascade 删除评论及其所有子评论（硬删除）
func (s *CommentService) DeleteCascade(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var exists bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM comments WHERE id = ?)`, id).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check comment: %w", err)
	}
	if !exists {
		return fmt.Errorf("评论不存在")
	}

	_, err = tx.Exec(`
		WITH RECURSIVE descendants AS (
			SELECT id FROM comments WHERE id = ?
			UNION ALL
			SELECT c.id FROM comments c
			INNER JOIN descendants d ON c.parent_id = d.id
		)
		DELETE FROM comments WHERE id IN descendants
	`, id)
	if err != nil {
		return fmt.Errorf("cascade delete: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	slog.Info("comment cascade deleted", "id", id)
	return nil
}

// DeleteOrphanComments 清理悬空评论（文章不存在 或 根评论已被删）
func (s *CommentService) DeleteOrphanComments() error {
	_, err := s.db.Exec(`
		WITH RECURSIVE descendants AS (
			SELECT id FROM comments WHERE article_id NOT IN (SELECT id FROM articles)
			UNION ALL
			SELECT c.id FROM comments c
			INNER JOIN descendants d ON c.parent_id = d.id
		)
		DELETE FROM comments WHERE id IN descendants
	`)
	if err != nil {
		return fmt.Errorf("delete orphan comments: %w", err)
	}

	_, err = s.db.Exec(`
		DELETE FROM comments
		WHERE is_deleted = 1
		  AND (
			  id IN (SELECT parent_id FROM comments WHERE parent_id IS NOT NULL)
		  	  OR id IN (SELECT root_id FROM comments WHERE root_id IS NOT NULL)
		  )
	`)
	if err != nil {
		return fmt.Errorf("delete dangling replies: %w", err)
	}

	slog.Info("orphan comments cleaned")
	return nil
}

// Delete 软删除评论
func (s *CommentService) Delete(id int64) error {
	result, err := s.db.Exec(`UPDATE comments SET is_deleted = 1 WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("评论不存在")
	}
	slog.Info("comment deleted", "id", id)
	return nil
}
