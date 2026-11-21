package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"kanban-dashboard/internal/domain/board"
)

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
