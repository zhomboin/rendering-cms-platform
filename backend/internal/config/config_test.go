package config

import "testing"

func TestLoadUsesDefaultsForOptionalRuntimeValues(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
	if cfg.FrontendOrigin != "http://127.0.0.1:5173" {
		t.Fatalf("FrontendOrigin = %q, want default frontend origin", cfg.FrontendOrigin)
	}
	if len(cfg.FrontendOrigins) != 1 || cfg.FrontendOrigins[0] != "http://127.0.0.1:5173" {
		t.Fatalf("FrontendOrigins = %#v, want default frontend origin list", cfg.FrontendOrigins)
	}
	if cfg.LogDir != "logs" {
		t.Fatalf("LogDir = %q, want logs", cfg.LogDir)
	}
	if cfg.AppEnv != "production" {
		t.Fatalf("AppEnv = %q, want production", cfg.AppEnv)
	}
	if cfg.DevBootstrapAdmin {
		t.Fatal("DevBootstrapAdmin = true, want false by default")
	}
	if cfg.PublicReadRatePerSecond != 20 || cfg.PublicReadBurst != 40 || cfg.PublicSearchRatePerSecond != 5 || cfg.PublicSearchBurst != 10 {
		t.Fatalf("unexpected public rate defaults: %#v", cfg)
	}
	if cfg.PublicMaxInFlight != 128 || cfg.PublicRateLimitMaxClients != 10000 {
		t.Fatalf("unexpected public capacity defaults: %#v", cfg)
	}
	if cfg.ArticleLogRetention != 20 {
		t.Fatalf("ArticleLogRetention = %d, want 20", cfg.ArticleLogRetention)
	}
}

func TestLoadReadsArticleLogRetentionSettings(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("ARTICLE_LOG_RETENTION_LIMIT", "50")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ArticleLogRetention != 50 {
		t.Fatalf("ArticleLogRetention = %d, want 50", cfg.ArticleLogRetention)
	}

	t.Setenv("ARTICLE_LOG_RETENTION_LIMIT", "0")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ArticleLogRetention != 20 {
		t.Fatalf("ArticleLogRetention fallback = %d, want 20", cfg.ArticleLogRetention)
	}
}

func TestLoadReadsPublicRateLimitSettings(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("PUBLIC_READ_RATE_PER_SECOND", "12.5")
	t.Setenv("PUBLIC_READ_BURST", "25")
	t.Setenv("PUBLIC_SEARCH_RATE_PER_SECOND", "3")
	t.Setenv("PUBLIC_SEARCH_BURST", "6")
	t.Setenv("PUBLIC_MAX_IN_FLIGHT", "64")
	t.Setenv("PUBLIC_RATE_LIMIT_MAX_CLIENTS", "5000")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicReadRatePerSecond != 12.5 || cfg.PublicReadBurst != 25 || cfg.PublicSearchRatePerSecond != 3 || cfg.PublicSearchBurst != 6 {
		t.Fatalf("unexpected public rate config: %#v", cfg)
	}
	if cfg.PublicMaxInFlight != 64 || cfg.PublicRateLimitMaxClients != 5000 {
		t.Fatalf("unexpected public capacity config: %#v", cfg)
	}
}

func TestLoadRejectsNonFinitePublicRateLimitSettings(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("PUBLIC_READ_RATE_PER_SECOND", "NaN")
	t.Setenv("PUBLIC_SEARCH_RATE_PER_SECOND", "+Inf")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicReadRatePerSecond != 20 {
		t.Fatalf("PublicReadRatePerSecond = %v, want safe default 20", cfg.PublicReadRatePerSecond)
	}
	if cfg.PublicSearchRatePerSecond != 5 {
		t.Fatalf("PublicSearchRatePerSecond = %v, want safe default 5", cfg.PublicSearchRatePerSecond)
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() returned nil error, want JWT secret validation error")
	}
}

func TestLoadFallsBackToDefaultLogRetention(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("LOG_RETENTION_DAYS", "0")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.LogRetentionDays != 30 {
		t.Fatalf("LogRetentionDays = %d, want default 30 for invalid value", cfg.LogRetentionDays)
	}
}

func TestLoadReadsDatabaseAndS3Settings(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("DATABASE_URL", "postgres://rendering:secret@127.0.0.1:5432/rendering_cms?sslmode=disable")
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("FRONTEND_ORIGIN", "http://localhost:5173")
	t.Setenv("LOG_DIR", "/var/log/rendering-cms-platform")
	t.Setenv("LOG_RETENTION_DAYS", "7")
	t.Setenv("APP_ENV", "development")
	t.Setenv("DEV_BOOTSTRAP_ADMIN", "true")
	t.Setenv("DEV_ADMIN_EMAIL", "admin@example.invalid")
	t.Setenv("DEV_ADMIN_NAME", "Dev Admin")
	t.Setenv("DEV_ADMIN_PASSWORD", "synthetic-local-test-password")
	t.Setenv("S3_ENDPOINT", "http://127.0.0.1:9000")
	t.Setenv("S3_INTERNAL_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_REGION", "us-east-1")
	t.Setenv("S3_BUCKET", "rendering-assets")
	t.Setenv("S3_ACCESS_KEY_ID", "rendering")
	t.Setenv("S3_SECRET_ACCESS_KEY", "synthetic-local-test-password")
	t.Setenv("S3_USE_PATH_STYLE", "true")
	t.Setenv("S3_PUBLIC_BASE_URL", "https://assets.rendering.me")
	t.Setenv("S3_BLOG_IMAGE_PREFIX", "blog-images")
	t.Setenv("S3_ASSET_FILE_PREFIX", "files")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.LogRetentionDays != 7 {
		t.Fatalf("LogRetentionDays = %d, want 7", cfg.LogRetentionDays)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("DatabaseURL is empty")
	}
	if cfg.S3.InternalEndpoint != "http://minio:9000" {
		t.Fatalf("S3.InternalEndpoint = %q", cfg.S3.InternalEndpoint)
	}
	if cfg.S3.Bucket != "rendering-assets" {
		t.Fatalf("S3.Bucket = %q, want rendering-assets", cfg.S3.Bucket)
	}
	if !cfg.S3.UsePathStyle {
		t.Fatal("S3.UsePathStyle = false, want true")
	}
	if cfg.S3.PublicBaseURL != "https://assets.rendering.me" {
		t.Fatalf("S3.PublicBaseURL = %q, want configured public base URL", cfg.S3.PublicBaseURL)
	}
	if cfg.S3.BlogImagePrefix != "blog-images" {
		t.Fatalf("S3.BlogImagePrefix = %q, want blog-images", cfg.S3.BlogImagePrefix)
	}
	if cfg.S3.AssetFilePrefix != "files" {
		t.Fatalf("S3.AssetFilePrefix = %q, want files", cfg.S3.AssetFilePrefix)
	}
	if cfg.LogDir != "/var/log/rendering-cms-platform" {
		t.Fatalf("LogDir = %q, want configured log dir", cfg.LogDir)
	}
	if cfg.AppEnv != "development" {
		t.Fatalf("AppEnv = %q, want development", cfg.AppEnv)
	}
	if !cfg.DevBootstrapAdmin {
		t.Fatal("DevBootstrapAdmin = false, want true")
	}
	if cfg.DevAdminEmail != "admin@example.invalid" {
		t.Fatalf("DevAdminEmail = %q, want admin@example.invalid", cfg.DevAdminEmail)
	}
	if cfg.DevAdminName != "Dev Admin" {
		t.Fatalf("DevAdminName = %q, want Dev Admin", cfg.DevAdminName)
	}
	if cfg.DevAdminPassword != "synthetic-local-test-password" {
		t.Fatalf("DevAdminPassword = %q, want configured dev password", cfg.DevAdminPassword)
	}
}

func TestLoadUsesDefaultS3Prefixes(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.S3.BlogImagePrefix != "blog" {
		t.Fatalf("S3.BlogImagePrefix = %q, want blog", cfg.S3.BlogImagePrefix)
	}
	if cfg.S3.AssetFilePrefix != "assets" {
		t.Fatalf("S3.AssetFilePrefix = %q, want assets", cfg.S3.AssetFilePrefix)
	}
}

func TestLoadDefaultsS3PathStyleToFalse(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.S3.UsePathStyle {
		t.Fatal("S3.UsePathStyle = true, want false")
	}
}

func TestLoadReadsMultipleFrontendOrigins(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("FRONTEND_ORIGINS", "http://127.0.0.1:3000, http://127.0.0.1:5173")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	want := []string{"http://127.0.0.1:3000", "http://127.0.0.1:5173"}
	if len(cfg.FrontendOrigins) != len(want) {
		t.Fatalf("FrontendOrigins = %#v, want %#v", cfg.FrontendOrigins, want)
	}
	for i := range want {
		if cfg.FrontendOrigins[i] != want[i] {
			t.Fatalf("FrontendOrigins = %#v, want %#v", cfg.FrontendOrigins, want)
		}
	}
}

func TestLoadDisablesMFAByDefaultWithoutSMTP(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.SMTP.Port != 465 {
		t.Fatalf("SMTPPort = %d, want 465", cfg.SMTP.Port)
	}
	if cfg.SMTP.Configured() {
		t.Fatal("SMTP should be unconfigured by default")
	}
	if cfg.LoginMFAEnabled {
		t.Fatal("LoginMFAEnabled = true, want false when SMTP is unconfigured")
	}
	if cfg.LoginMFADevLog {
		t.Fatal("LoginMFADevLog = true, want false by default")
	}
}

func TestLoadEnablesMFAWhenSMTPConfigured(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_USERNAME", "cms@example.com")
	t.Setenv("SMTP_PASSWORD", "授权码或密码")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if !cfg.SMTP.Configured() {
		t.Fatal("SMTP should be configured")
	}
	if !cfg.LoginMFAEnabled {
		t.Fatal("LoginMFAEnabled = false, want true when SMTP is configured")
	}
}

func TestLoadHonorsExplicitMFAFlag(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("APP_ENV", "development")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_USERNAME", "cms@example.com")
	t.Setenv("SMTP_PASSWORD", "授权码或密码")
	t.Setenv("LOGIN_MFA_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.LoginMFAEnabled {
		t.Fatal("LoginMFAEnabled = true, want explicit false to win over SMTP")
	}

	t.Setenv("LOGIN_MFA_ENABLED", "true")
	t.Setenv("LOGIN_MFA_DEV_LOG", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if !cfg.LoginMFAEnabled || !cfg.LoginMFADevLog {
		t.Fatalf("LoginMFAEnabled = %v LoginMFADevLog = %v, want both true", cfg.LoginMFAEnabled, cfg.LoginMFADevLog)
	}
}

func TestLoadReadsSMTPFromSettings(t *testing.T) {
	t.Setenv("JWT_SECRET", "synthetic-configuration-test-secret")
	t.Setenv("SMTP_HOST", "smtp.qq.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USERNAME", "cms@example.com")
	t.Setenv("SMTP_PASSWORD", "secret")
	t.Setenv("SMTP_FROM", "no-reply@example.com")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.SMTP.Host != "smtp.qq.com" || cfg.SMTP.Port != 587 || cfg.SMTP.From != "no-reply@example.com" {
		t.Fatalf("SMTP = %#v, want custom host/port/from", cfg.SMTP)
	}

	t.Setenv("SMTP_PORT", "0")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.SMTP.Port != 465 {
		t.Fatalf("SMTPPort fallback = %d, want 465", cfg.SMTP.Port)
	}
}
