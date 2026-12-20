package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr string
	DatabaseURL string
	JWTSecret []byte
	SessionTTL time.Duration
	CookieSecure bool
	UploadDir string
	MaxUploadBytes int64
	MaxPhotos int
	VKClientID string
	VKClientSecret string
	VKRedirectURI string
	DevAuthEnabled bool
	TemplatesDir string
	StaticDir string
	MigrationsDir string
	SeedPlaceholder string
}

func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, err
	}

	cfg := &Config {
		HTTPAddr: envOr("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		UploadDir: envOr("UPLOAD_DIR", "uploads"),
		VKClientID: os.Getenv("VK_CLIENT_ID"),
		VKClientSecret: os.Getenv("VK_CLIENT_SECRET"),
		VKRedirectURI: envOr("VK_REDIRECT_URI", "http://localhost:8080/auth/vk/callback"),
		TemplatesDir: envOr("TEMPLATES_DIR", "web/templates"),
		StaticDir: envOr("STATIC_DIR", "web/static"),
		MigrationsDir: envOr("MIGRATIONS_DIR", "migrations"),
	}

	var err error

	cfg.JWTSecret, err = parseSecret(os.Getenv("JWT_SECRET"))
	if err != nil {
		return nil, err
	}

	cfg.SessionTTL, err = parseDuration(envOr("SESSION_TTL", "168h"), 168*time.Hour)
	if err != nil {
		return nil, fmt.Errorf("SESSION_TTL: %w", err)
	}

	cfg.CookieSecure, err = parseBool(envOr("COOKIE_SECURE","false"))
	if err != nil {
		return nil, fmt.Errorf("COOKIE_SECURE: %w", err)
	}

	cfg.DevAuthEnabled, err = parseBool(envOr("DEV_AUTH_ENABLED", "false"))
	if err != nil {
		return nil, fmt.Errorf("DEV_AUTH_ENABLED: %w", err)
	}

	cfg.MaxUploadBytes, err = parseInt64(envOr("MAX_UPLOAD_MB", "10"), 10)
	if err != nil {
		return nil, fmt.Errorf("MAX_UPLOAD_MB: %w", err)
	}
	cfg.MaxUploadBytes *= 1024 * 1024

	cfg.MaxPhotos, err = parseInt(envOr("MAX_PHOTOS", "5"), 5)
	if err != nil || cfg.MaxPhotos < 1 || cfg.MaxPhotos > 5{
		return nil, errors.New("MAX_PHOTOS должен быть целым числом от 1 до 5")
	}

	if cfg.DatabaseURL == ""{
		return nil, errors.New("не задана DATABASE_URL")
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET не менее 32 символов")
	}
	if cfg.DevAuthEnabled && cfg.CookieSecure {
		return nil, errors.New("DEV_AUTH_ENABLED нельзя совмещать с COOKIE_SECURE=true")
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true, nil
	case "0", "false", "no":
		return false, nil
	default:
		return false, fmt.Errorf("некорректное булево значение %q", raw)
	}
}

func parseDuration(raw string, fallback time.Duration) (time.Duration, error) {
	if raw == "" {
		return fallback,nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, err
	}
	if d< time.Minute {
		return 0, errors.New("длительность не дольше минуты")
	}
	return d, nil
}
func parseInt64(raw string, fallback int64) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("некорректное положительное число %q", raw)
	}
	return n, nil
}
func parseInt(raw string, fallback int) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return n, nil
}
func parseSecret(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("не задана обязательная переменная JWT_SECRET")
	}
	return []byte(raw), nil
}
func loadDotEnv(path string) error{
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#"){
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		if !ok{
			return fmt.Errorf("%s:%d: ожидался формат KEY=VALUE", path, line)
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if os.Getenv(key) == "" {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}