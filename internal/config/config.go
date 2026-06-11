package config

import (
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"tiny-rag-mcp-adapter/internal/apperror"
)

// Scope 是 agent 可见 knowledge_scope 到 tiny_rag 内部 kb/index 的映射。
type Scope struct {
	Name    string
	KBID    string
	IndexID string
}

// Config 保存 MCP adapter 的全部运行时配置。
type Config struct {
	HTTPBaseURL               string
	HTTPAPIKey                string
	DefaultScope              string
	Scopes                    map[string]Scope
	RetrievalMode             string
	Timeout                   time.Duration
	UpstreamMaxRetries        int
	RetryBaseDelay            time.Duration
	RetryMaxDelay             time.Duration
	MaxRequestBytes           int
	MaxQueryChars             int
	MaxScopeChars             int
	SearchMaxResults          int
	ResultTextMaxChars        int
	FallbackMaxTotalChars     int
	FallbackMaxCharsPerResult int
	LogQueryText              bool
}

// LoadFromEnv 从环境变量加载配置，并在启动期拒绝缺失或越界参数。
func LoadFromEnv() (Config, error) {
	cfg := Config{
		HTTPBaseURL:               strings.TrimRight(os.Getenv("TINY_RAG_HTTP_BASE_URL"), "/"),
		HTTPAPIKey:                os.Getenv("TINY_RAG_HTTP_API_KEY"),
		DefaultScope:              strings.ToLower(envString("TINY_RAG_DEFAULT_SCOPE", "spec")),
		RetrievalMode:             strings.ToLower(envString("TINY_RAG_MCP_RETRIEVAL_MODE", "auto")),
		Timeout:                   time.Duration(envInt("TINY_RAG_MCP_TIMEOUT_SECONDS", 60)) * time.Second,
		UpstreamMaxRetries:        envInt("TINY_RAG_MCP_UPSTREAM_MAX_RETRIES", 1),
		RetryBaseDelay:            time.Duration(envInt("TINY_RAG_MCP_UPSTREAM_RETRY_BASE_MS", 100)) * time.Millisecond,
		RetryMaxDelay:             time.Duration(envInt("TINY_RAG_MCP_UPSTREAM_RETRY_MAX_MS", 300)) * time.Millisecond,
		MaxRequestBytes:           envInt("TINY_RAG_MCP_MAX_REQUEST_BYTES", 32768),
		MaxQueryChars:             envInt("TINY_RAG_MCP_MAX_QUERY_CHARS", 2000),
		MaxScopeChars:             envInt("TINY_RAG_MCP_MAX_SCOPE_CHARS", 64),
		SearchMaxResults:          envInt("TINY_RAG_MCP_SEARCH_MAX_RESULTS", 5),
		ResultTextMaxChars:        envInt("TINY_RAG_MCP_RESULT_TEXT_MAX_CHARS", 1200),
		FallbackMaxTotalChars:     envInt("TINY_RAG_MCP_FALLBACK_MAX_TOTAL_CHARS", 4000),
		FallbackMaxCharsPerResult: envInt("TINY_RAG_MCP_FALLBACK_MAX_CHARS_PER_RESULT", 500),
		LogQueryText:              strings.EqualFold(os.Getenv("TINY_RAG_MCP_LOG_QUERY_TEXT"), "true"),
	}
	cfg.Scopes = loadScopes()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ResolveScope 将空 scope 解析为默认 scope，将未知 scope 拒绝给调用方处理。
func (c Config) ResolveScope(scope string) (Scope, bool) {
	if strings.TrimSpace(scope) == "" {
		scope = c.DefaultScope
	}
	value, ok := c.Scopes[strings.ToLower(strings.TrimSpace(scope))]
	return value, ok
}

// Validate 在启动期验证配置，避免请求时才暴露配置错误。
func (c Config) Validate() error {
	if strings.TrimSpace(c.HTTPBaseURL) == "" {
		return configError("TINY_RAG_HTTP_BASE_URL is required")
	}
	if strings.TrimSpace(c.HTTPAPIKey) == "" {
		return configError("TINY_RAG_HTTP_API_KEY is required")
	}
	if _, ok := c.ResolveScope(c.DefaultScope); !ok {
		return configError("default scope is not configured")
	}
	if c.SearchMaxResults < 1 || c.SearchMaxResults > 10 {
		return configError("TINY_RAG_MCP_SEARCH_MAX_RESULTS must be between 1 and 10")
	}
	if c.ResultTextMaxChars < 100 || c.ResultTextMaxChars > 3000 {
		return configError("TINY_RAG_MCP_RESULT_TEXT_MAX_CHARS must be between 100 and 3000")
	}
	if c.MaxRequestBytes <= 0 || c.MaxQueryChars <= 0 || c.MaxScopeChars <= 0 {
		return configError("request, query, and scope limits must be positive")
	}
	if !validRetrievalMode(c.RetrievalMode) {
		return configError("TINY_RAG_MCP_RETRIEVAL_MODE must be auto, dense, lexical, or hybrid")
	}
	if c.UpstreamMaxRetries < 0 || c.UpstreamMaxRetries > 2 {
		return configError("TINY_RAG_MCP_UPSTREAM_MAX_RETRIES must be between 0 and 2")
	}
	if c.RetryBaseDelay <= 0 || c.RetryMaxDelay <= 0 || c.RetryMaxDelay < c.RetryBaseDelay {
		return configError("retry delays must be positive and max must be >= base")
	}
	return nil
}

func envString(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func loadScopes() map[string]Scope {
	raw := envString("TINY_RAG_SCOPES", "spec")
	scopes := make(map[string]Scope)
	for _, item := range strings.Split(raw, ",") {
		name := strings.ToLower(strings.TrimSpace(item))
		if name == "" {
			continue
		}
		suffix := scopeEnvSuffix(name)
		kbID := strings.TrimSpace(os.Getenv("TINY_RAG_SCOPE_" + suffix + "_KB_ID"))
		indexID := strings.TrimSpace(os.Getenv("TINY_RAG_SCOPE_" + suffix + "_INDEX_ID"))
		if kbID == "" || indexID == "" {
			continue
		}
		scopes[name] = Scope{Name: name, KBID: kbID, IndexID: indexID}
	}
	return scopes
}

func scopeEnvSuffix(scope string) string {
	var builder strings.Builder
	for _, r := range scope {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(unicode.ToUpper(r))
			continue
		}
		builder.WriteByte('_')
	}
	return builder.String()
}

func validRetrievalMode(mode string) bool {
	switch strings.ToLower(mode) {
	case "auto", "dense", "lexical", "hybrid":
		return true
	default:
		return false
	}
}

func configError(message string) *apperror.Error {
	return apperror.New("CONFIGURATION_ERROR", message)
}
