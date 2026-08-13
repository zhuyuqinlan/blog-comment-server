package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode"
)

// Response 统一返回格式
type Response struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Response{
		Code: status,
		Msg:  http.StatusText(status),
		Data: data,
	})
}

func writeJSONMsg(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Response{
		Code: status,
		Msg:  msg,
	})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSONMsg(w, status, msg)
}

// normalizeCaptchaCode 归一化用户输入的验证码答案：
//  - 去掉首尾及中间的空白（含全角空格 U+3000）
//  - 全角数字 ０-９ 转半角 0-9（中文输入法常见）
// 这样可以避免"答案算对了但输入法输出全角数字导致校验不通过"的问题。
func normalizeCaptchaCode(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if r >= 0xFF10 && r <= 0xFF19 { // ０-９
			b.WriteRune(r - 0xFF10 + '0')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
