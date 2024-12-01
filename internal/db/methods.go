package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

type StoreImpl struct {
	db *sqlx.DB
}

type UsernameTakenError string

func (e UsernameTakenError) Error() string {
	return fmt.Sprintf("%s is already taken", string(e))
}

func (s StoreImpl) CreateUser(ctx context.Context, username string, password string) (*User, error) { // TODO: extract hashing
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}
	q := s.db.Rebind(`
		INSERT INTO users (username, password_hash) VALUES (?, ?)
		ON CONFLICT (username) DO NOTHING RETURNING *
	`)
	var user User
	err = s.db.GetContext(ctx, &user, q, username, string(hashedBytes))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, UsernameTakenError(username)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create new user: %w", err)
	}
	return &user, nil
}

func (s StoreImpl) RetrieveAllUsers(ctx context.Context) ([]*User, error) {
	var users []*User
	err := s.db.SelectContext(ctx, &users, "SELECT * FROM users ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve users: %w", err)
	}
	return users, nil
}

func (s StoreImpl) RetrieveUser(ctx context.Context, username string) (*User, error) {
	var user User
	q := s.db.Rebind("SELECT * FROM users WHERE username = ?")
	err := s.db.GetContext(ctx, &user, q, username)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve user: %w", err)
	}
	return &user, nil
}

func (s StoreImpl) UpdateUsername(ctx context.Context, id int64, newUsername string) error {
	q := s.db.Rebind("UPDATE users SET username = ? WHERE id = ?")
	result, err := s.db.ExecContext(ctx, q, newUsername, id)
	if err != nil {
		return fmt.Errorf("failed to update username: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check updated username rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("user %d not found: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) UpdatePassword(ctx context.Context, id int64, newPassword string) error {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost) // TODO: extract hashing
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	q := s.db.Rebind("UPDATE users SET password_hash = ? WHERE id = ?")
	result, err := s.db.ExecContext(ctx, q, string(hashedBytes), id)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check updated password rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("user %d not found: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) UpdateAdminStatus(ctx context.Context, id int64, isAdmin bool) error {
	q := s.db.Rebind("UPDATE users SET is_admin = ? WHERE id = ?")
	result, err := s.db.ExecContext(ctx, q, isAdmin, id)
	if err != nil {
		return fmt.Errorf("failed to update admin status: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check updated admin status rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("user %d not found: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) DeleteUser(ctx context.Context, id int64) error {
	q := s.db.Rebind("DELETE from users WHERE id = ?")
	result, err := s.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check deleted user rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("user %d not found: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) CreateLink(ctx context.Context, url string, userId int64) (*Link, error) {
	var link Link
	q := s.db.Rebind("INSERT INTO links (url, created_by) VALUES (?, ?) RETURNING *")
	err := s.db.GetContext(ctx, &link, q, url, userId)
	if err != nil {
		return nil, fmt.Errorf("failed to create new link: %w", err)
	}
	return &link, nil
}

func (s StoreImpl) RetrieveLink(ctx context.Context, id int64, bumpVisit bool) (*Link, error) {
	var link Link
	qOnly := s.db.Rebind("SELECT * FROM links WHERE id = ?")
	qBump := s.db.Rebind("UPDATE links SET visits = visits + 1 WHERE id = ? RETURNING *")
	var err error
	if bumpVisit {
		err = s.db.GetContext(ctx, &link, qBump, id)
	} else {
		err = s.db.GetContext(ctx, &link, qOnly, id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve link: %w", err)
	}
	return &link, nil
}

func (s StoreImpl) IncrementVisits(ctx context.Context, deltas map[int64]int64) error {
	if len(deltas) == 0 {
		return nil
	}
	qStart := "WITH v(id, delta) AS (VALUES "
	rows := make([]string, len(deltas))
	for i := range rows {
		rows[i] = "(CAST(? AS BIGINT), CAST(? AS BIGINT))"
	}
	qMid := strings.Join(rows, ", ")
	qEnd := ") UPDATE links SET visits = links.visits + v.delta FROM v WHERE links.id = v.id"
	qArgs := make([]any, 0, len(deltas)*2)
	for id, delta := range deltas {
		qArgs = append(qArgs, id, delta)
	}
	q := s.db.Rebind(qStart + qMid + qEnd)
	_, err := s.db.ExecContext(ctx, q, qArgs...)
	if err != nil {
		return fmt.Errorf("failed to increment visits: %w", err)
	}
	return nil
}

func (s StoreImpl) DeleteLink(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, s.db.Rebind("DELETE from links WHERE id = ?"), id)
	if err != nil {
		return fmt.Errorf("failed to delete link: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check deleted link rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("link %d not found: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) RetrieveLinksForUser(ctx context.Context, userId int64, limit int64, offset int64) (int64, []*Link, error) {
	var count int64
	links := make([]*Link, limit)
	q := s.db.Rebind(`
		SELECT id, url, visits, created_by, created_at, COUNT(*) OVER () AS total
		FROM links WHERE created_by = ? ORDER BY id LIMIT ? OFFSET ?
	`)
	err := s.db.SelectContext(ctx, &links, q, userId, limit, offset)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to fetch links: %w", err)
	}
	if len(links) > 0 {
		count = links[0].Total
	} else if offset > 0 {
		qCount := s.db.Rebind("SELECT count(*) FROM links WHERE created_by = ?")
		if err := s.db.GetContext(ctx, &count, qCount, userId); err != nil {
			return 0, nil, fmt.Errorf("failed to count links: %w", err)
		}
	}
	return count, links, nil
}

func (s StoreImpl) CreateToken(ctx context.Context, token string, userId int64) (*Token, error) {
	var t Token
	q := s.db.Rebind("INSERT INTO tokens (token, user_id) VALUES (?, ?) RETURNING *")
	err := s.db.GetContext(ctx, &t, q, token, userId)
	if err != nil {
		return nil, fmt.Errorf("failed to create token: %w", err)
	}
	return &t, nil
}

func (s StoreImpl) RetrieveAllTokens(ctx context.Context, userId int64) ([]*Token, error) {
	var tokens []*Token
	q := s.db.Rebind("SELECT * FROM tokens WHERE user_id = ? ORDER BY created_at DESC")
	err := s.db.SelectContext(ctx, &tokens, q, userId)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve tokens: %w", err)
	}
	return tokens, nil
}

func (s StoreImpl) DeleteTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}
	q, args, err := sqlx.In("DELETE FROM tokens WHERE token IN (?)", tokens)
	if err != nil {
		return fmt.Errorf("failed to build delete tokens query: %w", err)
	}
	result, err := s.db.ExecContext(ctx, s.db.Rebind(q), args...)
	if err != nil {
		return fmt.Errorf("failed to delete tokens: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check deleted token rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("tokens not found: %w", sql.ErrNoRows)
	}
	return nil
}

func (s StoreImpl) RetrieveUserByToken(ctx context.Context, token string) (*User, error) {
	var user User
	q := s.db.Rebind(`
		SELECT u.* FROM users u
		INNER JOIN tokens t ON t.user_id = u.id
		WHERE t.token = ?
	`)
	err := s.db.GetContext(ctx, &user, q, token)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve user by token: %w", err)
	}
	return &user, nil
}

func (s StoreImpl) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("failed to close database connection: %w", err)
	}
	return nil
}
