package vkid

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (

	DefaultAuthorizeURL = "https://id.vk.ru/authorize"

	DefaultTokenURL = "https://id.vk.ru/oauth2/auth"
	
	DefaultUserInfoURL = "https://id.vk.ru/oauth2/user_info"

	DefaultLogoutURL = "https://id.vk.ru/oauth2/logout"
)


type Client struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	HTTPClient   *http.Client
	AuthorizeURL string
	TokenURL     string
	UserInfoURL  string
	LogoutURL    string
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	UserID       int64  `json:"user_id"`
	State        string `json:"state"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

type Profile struct {
	VKID      int64
	FirstName string
	LastName  string
	AvatarURL string
}

func (p Profile) FullName() string {
	return strings.TrimSpace(p.FirstName + " " + p.LastName)
}

func New(clientID, clientSecret, redirectURI string) *Client {
	return &Client{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURI:  redirectURI,
		HTTPClient:   &http.Client{Timeout: 10 * time.Second},
		AuthorizeURL: DefaultAuthorizeURL,
		TokenURL:     DefaultTokenURL,
		UserInfoURL:  DefaultUserInfoURL,
		LogoutURL:    DefaultLogoutURL,
	}
}

func GenerateState() (string, error) {
	return randomToken(32)
}


func GeneratePKCE() (verifier, challenge string, err error) {
	verifier, err = randomToken(32)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("генерация случайных байт: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (c *Client) AuthURL(state, codeChallenge string) string {
	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {c.ClientID},
		"redirect_uri":          {c.RedirectURI},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
		"scope":                 {"vkid.personal_info"},
		"lang_id":               {"0"},
	}
	return c.AuthorizeURL + "?" + params.Encode()
}


func (c *Client) Exchange(ctx context.Context, code, deviceID, state, codeVerifier string) (*TokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {codeVerifier},
		"client_id":     {c.ClientID},
		"device_id":     {deviceID},
		"redirect_uri":  {c.RedirectURI},
		"state":         {state},
	}
	if c.ClientSecret != "" {
		form.Set("service_token", c.ClientSecret)
	}

	var out TokenResponse
	if err := c.postForm(ctx, c.TokenURL, form, &out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("VK ID отклонил обмен кода: %s (%s)", out.Error, out.ErrorDesc)
	}
	if out.AccessToken == "" {
		return nil, errors.New("VK ID не вернул access_token")
	}
	return &out, nil
}

func (c *Client) UserInfo(ctx context.Context, accessToken string) (*Profile, error) {
	form := url.Values{
		"client_id":    {c.ClientID},
		"access_token": {accessToken},
	}
	var resp struct {
		Error     string `json:"error"`
		ErrorDesc string `json:"error_description"`
		User      struct {
			UserID    json.RawMessage `json:"user_id"`
			FirstName string          `json:"first_name"`
			LastName  string          `json:"last_name"`
			Avatar    string          `json:"avatar"`
		} `json:"user"`
	}
	if err := c.postForm(ctx, c.UserInfoURL, form, &resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("VK ID user_info: %s (%s)", resp.Error, resp.ErrorDesc)
	}
	vkID, err := parseVKID(resp.User.UserID)
	if err != nil {
		return nil, err
	}
	return &Profile{
		VKID:      vkID,
		FirstName: resp.User.FirstName,
		LastName:  resp.User.LastName,
		AvatarURL: resp.User.Avatar,
	}, nil
}

func (c *Client) Logout(ctx context.Context, accessToken string) error {
	if accessToken == "" {
		return nil
	}
	form := url.Values{
		"client_id":    {c.ClientID},
		"access_token": {accessToken},
	}
	var resp map[string]any
	return c.postForm(ctx, c.LogoutURL, form, &resp)
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("запрос к VK ID: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("VK ID вернул HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("разбор ответа VK ID: %w", err)
	}
	return nil
}

func parseVKID(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 {
		return 0, errors.New("VK ID не вернул user_id")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strconv.ParseInt(s, 10, 64)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, fmt.Errorf("некорректный user_id от VK ID: %w", err)
	}
	return n, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}