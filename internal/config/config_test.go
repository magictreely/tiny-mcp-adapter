package config

import (
	"errors"
	"testing"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
)

func TestLoadMapsDefaultScope(t *testing.T) {
	t.Setenv("TINY_RAG_HTTP_BASE_URL", "http://tiny_rag:8080/")
	t.Setenv("TINY_RAG_HTTP_API_KEY", "secret")
	t.Setenv("TINY_RAG_DEFAULT_SCOPE", "spec")
	t.Setenv("TINY_RAG_SCOPES", "spec")
	t.Setenv("TINY_RAG_SCOPE_SPEC_KB_ID", "ccs_material_welding_2025")
	t.Setenv("TINY_RAG_SCOPE_SPEC_INDEX_ID", "ccs_dense_qwen_v4_1024_clause_20260610_v1")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}

	scope, ok := cfg.ResolveScope("")
	if !ok {
		t.Fatalf("default scope was not resolved")
	}
	if cfg.HTTPBaseURL != "http://tiny_rag:8080" {
		t.Fatalf("HTTPBaseURL = %q", cfg.HTTPBaseURL)
	}
	if scope.Name != "spec" || scope.KBID == "" || scope.IndexID == "" {
		t.Fatalf("unexpected scope: %+v", scope)
	}
	if cfg.SearchMaxResults != 5 {
		t.Fatalf("SearchMaxResults = %d", cfg.SearchMaxResults)
	}
	if cfg.Timeout != 60*time.Second {
		t.Fatalf("Timeout = %s", cfg.Timeout)
	}
}

func TestLoadRejectsMissingScopeIDs(t *testing.T) {
	t.Setenv("TINY_RAG_HTTP_BASE_URL", "http://tiny_rag:8080")
	t.Setenv("TINY_RAG_HTTP_API_KEY", "secret")
	t.Setenv("TINY_RAG_DEFAULT_SCOPE", "spec")
	t.Setenv("TINY_RAG_SCOPES", "spec")

	_, err := LoadFromEnv()
	if err == nil {
		t.Fatalf("expected error")
	}
	assertAppCode(t, err, "CONFIGURATION_ERROR")
}

func TestResolveScopeRejectsUnknownScope(t *testing.T) {
	cfg := Config{
		DefaultScope: "spec",
		Scopes: map[string]Scope{
			"spec": {Name: "spec", KBID: "kb", IndexID: "idx"},
		},
	}

	if _, ok := cfg.ResolveScope("unknown"); ok {
		t.Fatalf("unknown scope resolved")
	}
}

func TestLoadScopesNormalizesEnvSuffix(t *testing.T) {
	t.Setenv("TINY_RAG_HTTP_BASE_URL", "http://tiny_rag:8080")
	t.Setenv("TINY_RAG_HTTP_API_KEY", "secret")
	t.Setenv("TINY_RAG_DEFAULT_SCOPE", "rules-2025")
	t.Setenv("TINY_RAG_SCOPES", "rules-2025")
	t.Setenv("TINY_RAG_SCOPE_RULES_2025_KB_ID", "kb")
	t.Setenv("TINY_RAG_SCOPE_RULES_2025_INDEX_ID", "idx")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	scope, ok := cfg.ResolveScope("RULES-2025")
	if !ok {
		t.Fatalf("scope was not resolved")
	}
	if scope.KBID != "kb" || scope.IndexID != "idx" {
		t.Fatalf("unexpected scope: %+v", scope)
	}
}

func TestValidateRejectsInvalidRetrievalMode(t *testing.T) {
	cfg := validConfig()
	cfg.RetrievalMode = "unsupported"

	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected error")
	}
	assertAppCode(t, err, "CONFIGURATION_ERROR")
}

func TestValidateRejectsInvalidLimits(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "max results low", mutate: func(c *Config) { c.SearchMaxResults = 0 }},
		{name: "max results high", mutate: func(c *Config) { c.SearchMaxResults = 11 }},
		{name: "result chars low", mutate: func(c *Config) { c.ResultTextMaxChars = 99 }},
		{name: "result chars high", mutate: func(c *Config) { c.ResultTextMaxChars = 3001 }},
		{name: "request bytes", mutate: func(c *Config) { c.MaxRequestBytes = 0 }},
		{name: "query chars", mutate: func(c *Config) { c.MaxQueryChars = 0 }},
		{name: "scope chars", mutate: func(c *Config) { c.MaxScopeChars = 0 }},
		{name: "retry count", mutate: func(c *Config) { c.UpstreamMaxRetries = 3 }},
		{name: "retry base", mutate: func(c *Config) { c.RetryBaseDelay = 0 }},
		{name: "retry max", mutate: func(c *Config) { c.RetryMaxDelay = 50 * time.Millisecond }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("expected error")
			}
			assertAppCode(t, err, "CONFIGURATION_ERROR")
		})
	}
}

func validConfig() Config {
	return Config{
		HTTPBaseURL:               "http://tiny_rag:8080",
		HTTPAPIKey:                "secret",
		DefaultScope:              "spec",
		Scopes:                    map[string]Scope{"spec": {Name: "spec", KBID: "kb", IndexID: "idx"}},
		RetrievalMode:             "auto",
		Timeout:                   60 * time.Second,
		UpstreamMaxRetries:        1,
		RetryBaseDelay:            100 * time.Millisecond,
		RetryMaxDelay:             300 * time.Millisecond,
		MaxRequestBytes:           32768,
		MaxQueryChars:             2000,
		MaxScopeChars:             64,
		SearchMaxResults:          5,
		ResultTextMaxChars:        1200,
		FallbackMaxTotalChars:     4000,
		FallbackMaxCharsPerResult: 500,
	}
}

func assertAppCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected apperror.Error, got %T: %v", err, err)
	}
	if appErr.Code != code {
		t.Fatalf("code = %s, want %s", appErr.Code, code)
	}
}
