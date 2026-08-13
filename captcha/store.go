// package documentation omitted, same as before
package captcha

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"math/rand/v2"
)

type Store struct {
	mu       sync.RWMutex
	items    map[string]captchaItem
	duration time.Duration
}

type captchaItem struct {
	answer    string
	expiresAt time.Time
	tries     int // 验证失败次数
}

func NewStore(expireSeconds int) *Store {
	s := &Store{
		items:    make(map[string]captchaItem),
		duration: time.Duration(expireSeconds) * time.Second,
	}
	go s.reapLoop()
	return s
}

type operation int

const (
	opAdd     operation = iota // 加法
	opSubtract                 // 减法
	opMultiply                 // 乘法
	opDivision                 // 除法
)

func randOp() operation {
	switch rand.IntN(4) {
	case 0:
		return opAdd
	case 1:
		return opSubtract
	case 2:
		return opMultiply
	default:
		return opDivision
	}
}

// Generate 生成验证码，返回 captcha_id 和答案
func (s *Store) Generate() (id string, question string, answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	op := randOp()
	var a, b int

	switch op {
	case opAdd:
		a = rand.IntN(200) + 10   // 10-209
		b = rand.IntN(200) + 10   // 10-209
	case opSubtract:
		a = rand.IntN(200) + 50   // 50-249
		b = rand.IntN(a-9) + 10   // 10~a-11，保证结果>=0
	case opMultiply:
		a = rand.IntN(9) + 1      // 1-9
		b = rand.IntN(9) + 1      // 1-9，最大乘积 81
	case opDivision:
		b = rand.IntN(8) + 2      // 2-9
		ans := rand.IntN(9) + 1   // 1-9
		a = b * ans               // 整除设计，保证无余数
	}

	id = fmt.Sprintf("%x", rand.Uint64())
	answer = fmt.Sprintf("%d", calcAnswer(op, a, b))

	switch op {
	case opAdd:
		question = fmt.Sprintf("%d + %d = ?", a, b)
	case opSubtract:
		question = fmt.Sprintf("%d - %d = ?", a, b)
	case opMultiply:
		question = fmt.Sprintf("%d x %d = ?", a, b)
	case opDivision:
		question = fmt.Sprintf("%d / %d = ?", a, b)
	}

	s.items[id] = captchaItem{
		answer:    answer,
		expiresAt: time.Now().Add(s.duration),
	}

	s.reap()
	slog.Info("captcha generated", "id", id[:8], "q", question, "ans", answer)
	return id, question, answer
}

func calcAnswer(op operation, a, b int) int {
	switch op {
	case opAdd:
		return a + b
	case opSubtract:
		return a - b
	case opMultiply:
		return a * b
	default:
		return a / b
	}
}

// Verify 校验验证码：不消耗验证码（允许重试）。仅对超期或超限才删除。
// 这样可以避免"第一次就答对了但因为其他原因请求失败导致验证码被误删"的问题。
func (s *Store) Verify(id string, code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	if !ok {
		slog.Warn("captcha verify", "reason", "not_found", "id", id[:min(len(id), 8)])
		return false
	}

	item.tries++

	// 检查过期
	if time.Now().After(item.expiresAt) {
		delete(s.items, id)
		slog.Warn("captcha verify", "reason", "expired", "tries", item.tries)
		return false
	}

	// 检查答案匹配
	match := item.answer == code

	if match {
		delete(s.items, id)
		slog.Info("captcha verify", "result", "success", "tries", item.tries, "code", code)
	} else {
		slog.Warn("captcha verify", "result", "mismatch", "expected", item.answer, "got", code, "tries", item.tries)
		// 失败多次后清除，防暴力破解
		if item.tries >= 10 {
			delete(s.items, id)
		}
	}

	return match
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Store) reap() {
	now := time.Now()
	for id, item := range s.items {
		if now.After(item.expiresAt) {
			delete(s.items, id)
		}
	}
}

func (s *Store) reapLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		countBefore := len(s.items)
		s.reap()
		countAfter := len(s.items)
		s.mu.Unlock()
		if countBefore != countAfter {
			slog.Debug("reap cleaned entries", "before", countBefore, "after", countAfter)
		}
	}
}
