package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kanban-dashboard/internal/domain/board"
)

const (
	listUsersSQL       = "SELECT id, user_name, email, created_at FROM `user` ORDER BY user_name ASC"
	findUserSQL        = "SELECT id, user_name, email, created_at FROM `user` WHERE id = ?"
	findAssigneeSQL    = "SELECT id, user_name FROM `user` WHERE id = ?"
	findUserByEmailSQL = "SELECT id, user_name, email, password_hash, created_at FROM `user` WHERE email = ?"
	insertUserSQL      = "INSERT INTO `user` (user_name, email, password_hash) VALUES (?, ?, ?)"
)

// ListUsers returns every registered user ordered by user_name.
func (r *BoardRepository) ListUsers(ctx context.Context) ([]board.User, error) {
	rows, err := r.db.QueryContext(ctx, listUsersSQL)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var users []board.User
	for rows.Next() {
		var u board.User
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

// FindUser returns one registered user by id.
func (r *BoardRepository) FindUser(ctx context.Context, userID int64) (board.User, error) {
	var u board.User
	err := r.db.QueryRowContext(ctx, findUserSQL, userID).Scan(&u.ID, &u.UserName, &u.Email, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return board.User{}, board.ErrUserNotFound
	}
	if err != nil {
		return board.User{}, fmt.Errorf("find user %d: %w", userID, err)
	}
	return u, nil
}

// FindAssignee returns the user a task can be assigned to.
func (r *BoardRepository) FindAssignee(ctx context.Context, userID int64) (board.Assignee, error) {
	var assignee board.Assignee

	err := r.db.QueryRowContext(ctx, findAssigneeSQL, userID).Scan(&assignee.ID, &assignee.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Assignee{}, board.ErrUserNotFound
	}
	if err != nil {
		return board.Assignee{}, fmt.Errorf("find user %d: %w", userID, err)
	}

	return assignee, nil
}

// FindUserByEmail returns one registered user by email.
func (r *BoardRepository) FindUserByEmail(ctx context.Context, email string) (board.User, error) {
	var u board.User
	err := r.db.QueryRowContext(ctx, findUserByEmailSQL, email).Scan(
		&u.ID,
		&u.UserName,
		&u.Email,
		&u.PasswordHash,
		&u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return board.User{}, board.ErrUserNotFound
	}
	if err != nil {
		return board.User{}, fmt.Errorf("find user by email: %w", err)
	}
	return u, nil
}

// CreateUser stores a new user and returns it with database defaults applied.
func (r *BoardRepository) CreateUser(ctx context.Context, user board.User) (board.User, error) {
	result, err := r.db.ExecContext(ctx, insertUserSQL, user.UserName, user.Email, user.PasswordHash)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if (errors.As(err, &mysqlErr) && mysqlErr.Number == 1062) ||
			strings.Contains(err.Error(), "1062") ||
			strings.Contains(err.Error(), "Duplicate entry") {
			errMsg := err.Error()
			if strings.Contains(errMsg, "uq_user_user_name") || strings.Contains(errMsg, "user_name") {
				return board.User{}, &board.UserNameTakenError{UserName: user.UserName}
			}
			if strings.Contains(errMsg, "uq_user_email") || strings.Contains(errMsg, "email") {
				return board.User{}, &board.EmailTakenError{Email: user.Email}
			}
			return board.User{}, &board.UserNameTakenError{UserName: user.UserName}
		}
		return board.User{}, fmt.Errorf("insert user: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return board.User{}, fmt.Errorf("user id: %w", err)
	}

	return r.FindUser(ctx, id)
}
