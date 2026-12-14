package handlers

import (
	"errors"
	"log"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/user"
)

var userNameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// Auth serves the authentication and session endpoints.
type Auth struct {
	getCurrentUser *application.GetCurrentUser
	registerUser   *application.RegisterUser
	loginUser      *application.LoginUser
}

// NewAuth builds the handler with its use cases.
func NewAuth(
	getCurrentUser *application.GetCurrentUser,
	registerUser *application.RegisterUser,
	loginUser *application.LoginUser,
) *Auth {
	return &Auth{
		getCurrentUser: getCurrentUser,
		registerUser:   registerUser,
		loginUser:      loginUser,
	}
}

type registerRequest struct {
	UserName string `json:"user_name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResponse struct {
	Token string       `json:"token"`
	User  userResponse `json:"user"`
}

// Register handles POST /auth/register.
func (h *Auth) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	userName := strings.TrimSpace(req.UserName)
	if !validateUserName(w, userName) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validateEmail(w, email) {
		return
	}

	if !validateRegisterPassword(w, req.Password) {
		return
	}

	result, err := h.registerUser.Execute(r.Context(), application.RegisterUserInput{
		UserName: userName,
		Email:    email,
		Password: req.Password,
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{}) {
			return
		}
		log.Printf("register user: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusCreated, authResponse{
		Token: result.Token,
		User:  newUserResponse(result.User),
	})
}

// Login handles POST /auth/login.
func (h *Auth) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validateEmail(w, email) {
		return
	}

	if !validateLoginPassword(w, req.Password) {
		return
	}

	result, err := h.loginUser.Execute(r.Context(), email, req.Password)
	if err != nil {
		if respondDomainError(w, err, errorIDs{}) {
			return
		}
		log.Printf("login user: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, authResponse{
		Token: result.Token,
		User:  newUserResponse(result.User),
	})
}

// Me handles GET /auth/me.
func (h *Auth) Me(w http.ResponseWriter, r *http.Request) {
	current, err := h.getCurrentUser.Execute(r.Context())
	if errors.Is(err, application.ErrUnauthenticated) || errors.Is(err, user.ErrUserNotFound) {
		RespondError(w, http.StatusUnauthorized, CodeInvalidToken, nil)
		return
	}
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newUserResponse(current))
}

func validateUserName(w http.ResponseWriter, userName string) bool {
	if userName == "" {
		respondField(w, "user_name", "required")
		return false
	}
	count := utf8.RuneCountInString(userName)
	if count < 3 {
		respondField(w, "user_name", "too_short")
		return false
	}
	if count > 50 {
		respondField(w, "user_name", "too_long")
		return false
	}
	if !userNameRegex.MatchString(userName) {
		respondField(w, "user_name", "invalid_format")
		return false
	}
	return true
}

func validateEmail(w http.ResponseWriter, email string) bool {
	if email == "" {
		respondField(w, "email", "required")
		return false
	}
	if utf8.RuneCountInString(email) > 254 {
		respondField(w, "email", "too_long")
		return false
	}
	if !isValidEmail(email) {
		respondField(w, "email", "invalid_format")
		return false
	}
	return true
}

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return false
	}
	domain := parts[1]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func validateRegisterPassword(w http.ResponseWriter, password string) bool {
	if password == "" {
		respondField(w, "password", "required")
		return false
	}
	if len(password) < 8 {
		respondField(w, "password", "too_short")
		return false
	}
	if len(password) > 72 {
		respondField(w, "password", "too_long")
		return false
	}
	return true
}

func validateLoginPassword(w http.ResponseWriter, password string) bool {
	if password == "" {
		respondField(w, "password", "required")
		return false
	}
	return true
}
