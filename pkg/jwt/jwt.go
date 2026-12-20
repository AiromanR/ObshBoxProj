package jwt

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrMalformed = errors.New("повреждённый формат JWT")
	ErrInvalidSignature = errors.New("неверная подпись JWT")
	ErrExpired = errors.New("срок действия сессии истёк")
)

type Claims struct {
	UserID    int64  `json:"uid"`
	CSRF      string `json:"csrf"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}


func Sign(secret []byte, userID int64, csrfToken string, ttl time.Duration) (string, error) {
	if len(secret) < 32 {
		return "", errors.New("jwt: секрет должен быть не короче 32 байт")
	}
	now := time.Now()
	hdrBytes, err := json.Marshal(header{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(Claims{
		UserID:    userID,
		CSRF:      csrfToken,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." +
		base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(unsigned))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return unsigned + "." + sig, nil
}

func Parse(secret []byte, token string) (Claims, error) {
	var claims Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, ErrMalformed
	}

	hdrRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claims, ErrMalformed
	}
	var hdr header
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil || hdr.Alg != "HS256" || hdr.Typ != "JWT" {
		return claims, ErrMalformed
	}

	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(unsigned))
	expectedSig := mac.Sum(nil)
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(expectedSig, gotSig) != 1 {
		return claims, ErrInvalidSignature
	}

	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, ErrMalformed
	}
	if err := json.Unmarshal(payloadRaw, &claims); err != nil {
		return claims, ErrMalformed
	}
	if claims.UserID <= 0 || claims.ExpiresAt == 0 {
		return claims, ErrMalformed
	}
	if time.Now().Unix() >= claims.ExpiresAt {
		return claims, ErrExpired
	}
	return claims, nil
}

func (c Claims) String() string {
	return fmt.Sprintf("uid=%d exp=%d", c.UserID, c.ExpiresAt)
}