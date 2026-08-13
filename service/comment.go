package service

import (
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/zhuyuqinlan/blog-comment-server/model"
)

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
		c.Replies = []*model.Comment{} // 确保不为 null

		node := &model.CommentNode{Comment: &c, Children: []*model.CommentNode{}}
		nodeMap[c.ID] = node

		if c.ParentID == nil || !rootID.Valid || rootID.Int64 == 0 {
			roots = append(roots, node)
		} else {
			// 找到根评论，加入其 children
			rootNode, ok := nodeMap[rootID.Int64]
			if ok {
				rootNode.Children = append(rootNode.Children, node)
			} else {
				// 根评论可能已被删除或不存在，当作顶层评论
				roots = append(roots, node)
			}
		}
	}

	// 转换为 API 返回格式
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
	// 参数校验
	req.Name = strings.TrimSpace(req.Name)
	req.Content = strings.TrimSpace(req.Content)
	req.Email = strings.TrimSpace(req.Email)
	req.Website = strings.TrimSpace(req.Website)

	if len(req.Name) < 2 || len(req.Name) > 50 {
		return nil, fmt.Errorf("名称长度需要在 2-50 个字符之间")
	}
	if len(req.Content) < 1 || len(req.Content) > 2000 {
		return nil, fmt.Errorf("评论内容长度需要在 1-2000 个字符之间")
	}
	if req.Email != "" && !strings.Contains(req.Email, "@") {
		return nil, fmt.Errorf("邮箱格式不正确")
	}

	// 计算邮箱 MD5
	emailMD5 := ""
	if req.Email != "" {
		h := md5.Sum([]byte(strings.ToLower(req.Email)))
		emailMD5 = hex.EncodeToString(h[:])
	}

	// 确保文章存在
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO articles (id, title) VALUES (?, '')`, req.ArticleID); err != nil {
		return nil, fmt.Errorf("ensure article: %w", err)
	}

	// 处理 parent_id 和 root_id
	var rootID sql.NullInt64
	if req.ParentID != nil {
		// 找到根评论
		var pid, rid sql.NullInt64
		err := s.db.QueryRow(`SELECT id, root_id FROM comments WHERE id = ? AND is_deleted = 0`, *req.ParentID).Scan(&pid, &rid)
		if err != nil {
			return nil, fmt.Errorf("父评论不存在")
		}
		if rid.Valid && rid.Int64 > 0 {
			rootID = rid
		} else {
			// 父评论本身就是根评论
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
