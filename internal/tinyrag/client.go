package tinyrag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
	"tiny-rag-mcp-adapter/internal/retry"
)

type requestIDKey struct{}

// WithRequestID 把一次 MCP tool 调用的 request_id 传给上游 tiny_rag。
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if strings.TrimSpace(requestID) == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey{}, requestID)
}

// Client 是 tiny_rag HTTP API 的轻量客户端。
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewClient 创建只通过 HTTP 调用 tiny_rag 的客户端。
func NewClient(baseURL string, apiKey string, timeout time.Duration) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: timeout},
	}
}

// Search 调用 tiny_rag /api/v1/search，并把上游错误转换成稳定错误结构。
func (c *Client) Search(ctx context.Context, payload SearchRequest) (SearchResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return SearchResponse{}, apperror.New("UPSTREAM_BAD_RESPONSE", fmt.Sprintf("encode search request: %v", err))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/search", bytes.NewReader(body))
	if err != nil {
		return SearchResponse{}, apperror.New("UPSTREAM_BAD_RESPONSE", fmt.Sprintf("create search request: %v", err))
	}
	req.Header.Set("Content-Type", "application/json")
	c.setCommonHeaders(req)

	var response SearchResponse
	if err := c.doJSON(req, &response); err != nil {
		return SearchResponse{}, err
	}
	return response, nil
}

// Health 调用 tiny_rag /health，用于 MCP tool 和 /readyz。
func (c *Client) Health(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return "", apperror.New("UPSTREAM_BAD_RESPONSE", fmt.Sprintf("create health request: %v", err))
	}
	c.setCommonHeaders(req)

	var response struct {
		Status string `json:"status"`
	}
	if err := c.doJSON(req, &response); err != nil {
		return "", err
	}
	if response.Status == "" {
		return "", apperror.New("UPSTREAM_BAD_RESPONSE", "health response missing status")
	}
	return response.Status, nil
}

func (c *Client) setCommonHeaders(req *http.Request) {
	req.Header.Set("X-API-Key", c.apiKey)
	if requestID, _ := req.Context().Value(requestIDKey{}).(string); requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}
}

func (c *Client) doJSON(req *http.Request, target any) error {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return classifyTransportError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		appErr := decodeErrorResponse(resp.StatusCode, resp.Body)
		if retry.ShouldRetryStatus(resp.StatusCode) {
			return retry.RetryableError{Err: appErr}
		}
		return appErr
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return apperror.New("UPSTREAM_BAD_RESPONSE", fmt.Sprintf("decode upstream response: %v", err))
	}
	return nil
}

func classifyTransportError(err error) error {
	appErr := apperror.New("UPSTREAM_UNAVAILABLE", "tiny_rag upstream is unavailable")
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		appErr = apperror.New("UPSTREAM_TIMEOUT", "tiny_rag upstream request timed out")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		appErr = apperror.New("UPSTREAM_TIMEOUT", "tiny_rag upstream request timed out")
	}
	return retry.RetryableError{Err: appErr}
}

func decodeErrorResponse(status int, body io.Reader) *apperror.Error {
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.NewDecoder(body).Decode(&envelope); err != nil {
		return &apperror.Error{
			Code:       "UPSTREAM_BAD_RESPONSE",
			Message:    fmt.Sprintf("decode upstream error response: %v", err),
			HTTPStatus: status,
			Details:    map[string]any{},
		}
	}
	code := envelope.Error.Code
	if code == "" {
		code = "UPSTREAM_BAD_RESPONSE"
	}
	message := envelope.Error.Message
	if message == "" {
		message = http.StatusText(status)
	}
	details := envelope.Error.Details
	if details == nil {
		details = map[string]any{}
	}
	return &apperror.Error{Code: code, Message: message, HTTPStatus: status, Details: details}
}
