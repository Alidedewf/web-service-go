package services

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"library-management-api/internal/apperror"
	"library-management-api/internal/auth"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

// Имена UNIQUE-ограничений таблицы users.
const (
	usersEmailKey    = "users_email_key"
	usersUsernameKey = "users_username_key"
)

// RegisterInput — данные регистрации.
type RegisterInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginInput — данные входа.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResult — ответ на успешный вход.
type LoginResult struct {
	Token     string       `json:"token"`
	TokenType string       `json:"tokenType"`
	ExpiresAt time.Time    `json:"expiresAt"`
	User      *models.User `json:"user"`
}

// AuthService — регистрация, вход и данные текущего пользователя.
type AuthService struct {
	store  *repository.Store
	tokens *auth.TokenManager
	// dummyHash выравнивает время ответа для несуществующего email.
	dummyHash []byte
}

// NewAuthService создаёт сервис аутентификации.
func NewAuthService(store *repository.Store, tokens *auth.TokenManager) *AuthService {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)
	return &AuthService{store: store, tokens: tokens, dummyHash: dummy}
}

// Register создаёт пользователя с ролью USER; пароль хранится как bcrypt-хеш.
func (s *AuthService) Register(ctx context.Context, in *RegisterInput) (*models.User, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = normalizeEmail(in.Email)
	if err := validateRegister(in); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Username:     in.Username,
		Email:        in.Email,
		PasswordHash: string(hash),
		Role:         models.RoleUser,
	}
	err = s.store.Users.Create(ctx, user)
	switch {
	case isDuplicate(err, usersEmailKey):
		return nil, apperror.Conflict("EMAIL_ALREADY_EXISTS", "Пользователь с таким email уже зарегистрирован")
	case isDuplicate(err, usersUsernameKey):
		return nil, apperror.Conflict("USERNAME_ALREADY_EXISTS", "Имя пользователя уже занято")
	case err != nil:
		return nil, err
	}
	return user, nil
}

// Login проверяет email и пароль и выпускает JWT.
func (s *AuthService) Login(ctx context.Context, in *LoginInput) (*LoginResult, error) {
	email := normalizeEmail(in.Email)
	if email == "" || in.Password == "" {
		return nil, apperror.Validation("VALIDATION_ERROR", "Поля email и password обязательны")
	}

	user, err := s.store.Users.GetByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(in.Password))
		return nil, invalidCredentials()
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)) != nil {
		return nil, invalidCredentials()
	}

	token, expiresAt, err := s.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, TokenType: "Bearer", ExpiresAt: expiresAt, User: user}, nil
}

// Me возвращает данные пользователя по ID из токена.
func (s *AuthService) Me(ctx context.Context, userID int) (*models.User, error) {
	user, err := s.store.Users.GetByID(ctx, userID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.Unauthorized("INVALID_TOKEN", "Пользователь из токена не найден")
	}
	return user, err
}

func validateRegister(in *RegisterInput) error {
	usernameLen := utf8.RuneCountInString(in.Username)
	switch {
	case usernameLen < MinUsernameLen || usernameLen > MaxUsernameLen:
		return apperror.Validation("VALIDATION_ERROR", "username должен содержать от 3 до 50 символов")
	case !isValidEmail(in.Email):
		return apperror.Validation("VALIDATION_ERROR", "Некорректный email")
	case utf8.RuneCountInString(in.Password) < MinPasswordLen:
		return apperror.Validation("VALIDATION_ERROR", "Пароль должен содержать не меньше 8 символов")
	case len(in.Password) > MaxPasswordBytes:
		return apperror.Validation("VALIDATION_ERROR", "Пароль слишком длинный")
	}
	return nil
}

func invalidCredentials() error {
	return apperror.Unauthorized("INVALID_CREDENTIALS", "Неверный email или пароль")
}
