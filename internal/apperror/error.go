package apperror

import "fmt"

// Error 表示适配器内部和上游调用统一返回的稳定错误结构。
type Error struct {
	Code       string
	Message    string
	HTTPStatus int
	Details    map[string]any
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.HTTPStatus > 0 {
		return fmt.Sprintf("%s: %s (http=%d)", e.Code, e.Message, e.HTTPStatus)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New 创建一个不携带敏感信息的适配器错误。
func New(code string, message string) *Error {
	return &Error{Code: code, Message: message, Details: map[string]any{}}
}
