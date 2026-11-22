package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kanban-dashboard/internal/domain/board"
)

// ErrInvalidToken reports a token that is malformed, not signed with the
// expected key, or expired.
var ErrInvalidToken = errors.New("invalid token")

// TokenService creates and validates JWT tokens signed with HS256.
type TokenService struct {
	secret []byte
}

// NewTokenService creates a new TokenService with the provided secret key.
func NewTokenService(secret string) *TokenService {
	return &TokenService{secret: []byte(secret)}
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtPayload struct {
	Sub      string `json:"sub"`
	UserName string `json:"user_name"`
	Email    string `json:"email"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

// GenerateToken creates a signed JWT valid for 24 hours for the given user.
func (s *TokenService) GenerateToken(u board.User) (string, error) {
	now := time.Now().UTC()
	iat := now.Unix()
	exp := iat + 86400 // 24 hours

	headerJSON, err := json.Marshal(jwtHeader{
		Alg: "HS256",
		Typ: "JWT",
	})
	if err != nil {
		return "", fmt.Errorf("marshal jwt header: %w", err)
	}

	payloadJSON, err := json.Marshal(jwtPayload{
		Sub:      strconv.FormatInt(u.ID, 10),
		UserName: u.UserName,
		Email:    u.Email,
		Iat:      iat,
		Exp:      exp,
	})
	if err != nil {
		return "", fmt.Errorf("marshal jwt payload: %w", err)
	}

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)

	unsignedToken := headerB64 + "." + payloadB64

	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(unsignedToken))
	signature := mac.Sum(nil)
	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)

	return unsignedToken + "." + signatureB64, nil
}

// ValidateToken verifies the signature and expiry of a JWT and returns the user
// id carried in its subject.
func (s *TokenService) ValidateToken(token string) (int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, ErrInvalidToken
	}

	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, ErrInvalidToken
	}
	var header jwtHeader
	if err := json.Unmarshal(headerJSON, &header); err != nil || header.Alg != "HS256" {
		return 0, ErrInvalidToken
	}

	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := mac.Sum(nil)

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(expected, signature) {
		return 0, ErrInvalidToken
	}

	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, ErrInvalidToken
	}
	var payload jwtPayload
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return 0, ErrInvalidToken
	}
	if payload.Exp <= time.Now().UTC().Unix() {
		return 0, ErrInvalidToken
	}

	userID, err := strconv.ParseInt(payload.Sub, 10, 64)
	if err != nil || userID <= 0 {
		return 0, ErrInvalidToken
	}

	return userID, nil
}
