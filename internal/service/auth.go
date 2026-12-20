package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"obshboxproj/internal/domain"
	"obshboxproj/pkg/jwt"
	"obshboxproj/pkg/vkid"
)

type AuthUserRepository interface {
	GetByID(ctx context.Context, id int64) (*domain.User, error)
	UpsertByVKID(ctx context.Context, vkID int64, fullName, avatarURL string) (*domain.User, error)
}

type VKProvider interface {
	AuthURL(state, codeChallenge string) string
	Exchange(ctx context.Context, code, deviceID, state, codeVerifier string) (*vkid.TokenResponse, error)
	UserInfo(ctx context.Context, accessToken string) (*vkid.Profile, error)
}

type pendingState struct {
	verifier  string
	returnTo  string
	createdAt time.Time
}

type AuthService struct {
	users          AuthUserRepository
	vk             VKProvider
	jwtSecret      []byte
	sessionTTL     time.Duration
	devAuthEnabled bool

	mu      sync.Mutex
	pending map[string]pendingState
}

func NewAuthService(users AuthUserRepository, vk VKProvider, secret []byte, ttl time.Duration, devEnabled bool) *AuthService {
	return &AuthService{
		users:          users,
		vk:             vk,
		jwtSecret:      secret,
		sessionTTL:     ttl,
		devAuthEnabled: devEnabled,
		pending:        make(map[string]pendingState),
	}
}

func (s *AuthService) VKConfigured() bool {
	return s.vk != nil
}

func (s *AuthService) DevAuthEnabled() bool {
	return s.devAuthEnabled
}

func (s *AuthService) StartVKLogin(_ context.Context, returnTo string) (string, error) {
	if s.vk == nil {
		return "", errors.New("авторизация VK ID не настроена на сервере")
	}
	if !isSafeLocalPath(returnTo) {
		returnTo = "/"
	}
	state, err := vkid.GenerateState()
	if err != nil {
		return "", err
	}
	verifier, challenge, err := vkid.GeneratePKCE()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupExpiredLocked()
	s.pending[state] = pendingState{
		verifier:  verifier,
		returnTo:  returnTo,
		createdAt: time.Now(),
	}
	return s.vk.AuthURL(state, challenge), nil
}

func (s *AuthService) CompleteVKLogin(ctx context.Context, code, state, deviceID string) (string, *domain.User, string, error) {
	if s.vk == nil {
		return "", nil, "", errors.New("авторизация VK ID не настроена")
	}
	if code == "" || state == "" || deviceID == "" {
		return "", nil, "", domain.ErrInvalidCredentials
	}

	s.mu.Lock()
	entry, ok := s.pending[state]
	if ok {
		delete(s.pending, state)
	}
	s.mu.Unlock()
	if !ok || time.Since(entry.createdAt) > 10*time.Minute {
		return "", nil, "", fmt.Errorf("%w: state не найден или истёк", domain.ErrInvalidCredentials)
	}

	tokens, err := s.vk.Exchange(ctx, code, deviceID, state, entry.verifier)
	if err != nil {
		return "", nil, "", err
	}
	profile, err := s.vk.UserInfo(ctx, tokens.AccessToken)
	if err != nil {
		return "", nil, "", err
	}
	if profile.FullName() == "" {
		profile.FirstName = fmt.Sprintf("Пользователь %d", profile.VKID)
	}
	user, err := s.users.UpsertByVKID(ctx, profile.VKID, profile.FullName(), profile.AvatarURL)
	if err != nil {
		return "", nil, "", fmt.Errorf("сохранение профиля VK ID: %w", err)
	}
	token, err := s.issueToken(user.ID)
	if err != nil {
		return "", nil, "", err
	}
	return token, user, entry.returnTo, nil
}

func (s *AuthService) DevLogin(ctx context.Context, userID int64) (string, *domain.User, error) {
	if !s.devAuthEnabled {
		return "", nil, domain.ErrForbidden
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	token, err := s.issueToken(user.ID)
	if err != nil {
		return "", nil, err
	}
	return token, user, nil
}

func (s *AuthService) ParseSession(token string) (jwt.Claims, error) {
	claims, err := jwt.Parse(s.jwtSecret, token)
	if err != nil {
		return jwt.Claims{}, domain.ErrUnauthorized
	}
	return claims, nil
}

func (s *AuthService) LoadUser(ctx context.Context, userID int64) (*domain.User, error) {
	return s.users.GetByID(ctx, userID)
}

func (s *AuthService) issueToken(userID int64) (string, error) {
	csrfBytes := make([]byte, 24)
	if _, err := rand.Read(csrfBytes); err != nil {
		return "", err
	}
	csrf := base64.RawURLEncoding.EncodeToString(csrfBytes)
	return jwt.Sign(s.jwtSecret, userID, csrf, s.sessionTTL)
}

func (s *AuthService) cleanupExpiredLocked() {
	now := time.Now()
	for k, v := range s.pending {
		if now.Sub(v.createdAt) > 10*time.Minute {
			delete(s.pending, k)
		}
	}
}

func isSafeLocalPath(p string) bool {
	if p == "" || p[0] != '/' || len(p) > 200 {
		return false
	}
	if len(p) > 1 && p[1] == '/' {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] == '\\' || p[i] < 0x20 {
			return false
		}
	}
	return true
}