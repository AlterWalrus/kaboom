package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kanban-dashboard/internal/domain/user"
)

const (
	listUsersSQL       = "SELECT id, user_name, email, created_at FROM `user` ORDER BY user_name ASC"
	findUserSQL        = "SELECT id, user_name, email, created_at FROM `user` WHERE id = ?"
	findAssigneeSQL    = "SELECT id, user_name FROM `user` WHERE id = ?"
	findUserByEmailSQL = "SELECT id, user_name, email, password_hash, created_at FROM `user` WHERE email = ?"
	insertUserSQL      = "INSERT INTO `user` (user_name, email, password_hash) VALUES (?, ?, ?)"
)

// UserRepository is the MySQL implementation of user.Repository.
type UserRepository struct {
	db *sql.DB
}

var _ user.Repository = (*UserRepository)(nil)

// NewUserRepository builds the repository around the connection pool.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// List returns every registered user ordered by user_name.
func (r *UserRepository) List(ctx context.Context) ([]user.User, error) {
	rows, err := r.db.QueryContext(ctx, listUsersSQL)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var users []user.User
	for rows.Next() {
		var u user.User
		if err := rows.Scan(&u.ID, &u.UserName, &u.Email, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

// Find returns one registered user by id.
func (r *UserRepository) Find(ctx context.Context, userID int64) (user.User, error) {
	var u user.User
	err := r.db.QueryRowContext(ctx, findUserSQL, userID).Scan(&u.ID, &u.UserName, &u.Email, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, user.ErrUserNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("find user %d: %w", userID, err)
	}
	return u, nil
}

// FindAssignee returns the user a task can be assigned to.
func (r *UserRepository) FindAssignee(ctx context.Context, userID int64) (user.Assignee, error) {
	var assignee user.Assignee

	err := r.db.QueryRowContext(ctx, findAssigneeSQL, userID).Scan(&assignee.ID, &assignee.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return user.Assignee{}, user.ErrUserNotFound
	}
	if err != nil {
		return user.Assignee{}, fmt.Errorf("find user %d: %w", userID, err)
	}

	return assignee, nil
}

// FindByEmail returns one registered user by email.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (user.User, error) {
	var u user.User
	err := r.db.QueryRowContext(ctx, findUserByEmailSQL, email).Scan(
		&u.ID,
		&u.UserName,
		&u.Email,
		&u.PasswordHash,
		&u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, user.ErrUserNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("find user by email: %w", err)
	}
	return u, nil
}

// Create stores a new user and returns it with database defaults applied.
func (r *UserRepository) Create(ctx context.Context, u user.User) (user.User, error) {
	result, err := r.db.ExecContext(ctx, insertUserSQL, u.UserName, u.Email, u.PasswordHash)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if (errors.As(err, &mysqlErr) && mysqlErr.Number == 1062) ||
			strings.Contains(err.Error(), "1062") ||
			strings.Contains(err.Error(), "Duplicate entry") {
			errMsg := err.Error()
			if strings.Contains(errMsg, "uq_user_user_name") || strings.Contains(errMsg, "user_name") {
				return user.User{}, &user.UserNameTakenError{UserName: u.UserName}
			}
			if strings.Contains(errMsg, "uq_user_email") || strings.Contains(errMsg, "email") {
				return user.User{}, &user.EmailTakenError{Email: u.Email}
			}
			return user.User{}, &user.UserNameTakenError{UserName: u.UserName}
		}
		return user.User{}, fmt.Errorf("insert user: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return user.User{}, fmt.Errorf("user id: %w", err)
	}

	return r.Find(ctx, id)
}
