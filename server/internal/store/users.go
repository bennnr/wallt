package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (d *DB) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, email, name, role, created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]User, 0)
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (d *DB) CreateUser(ctx context.Context, email, name, password, role string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := d.ExecContext(ctx,
		`INSERT INTO users (email, name, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
		email, name, string(hash), role, now)
	if err != nil {
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return d.UserByID(ctx, id)
}

func (d *DB) UpdateUser(ctx context.Context, id int64, name, email, password string) (User, error) {
	current, err := d.UserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	if current.Role != "admin" {
		return User{}, fmt.Errorf("only admin accounts can be updated here")
	}
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if name == "" {
		name = current.Name
	}
	if email == "" {
		email = current.Email
	}
	if email != current.Email {
		var exists int
		if err := d.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM users WHERE lower(email) = lower(?) AND id <> ?`, email, id).Scan(&exists); err != nil {
			return User{}, err
		}
		if exists > 0 {
			return User{}, ErrEmailTaken
		}
	}
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return User{}, err
		}
		_, err = d.ExecContext(ctx,
			`UPDATE users SET name = ?, email = ?, password_hash = ? WHERE id = ?`,
			name, email, string(hash), id)
		if err != nil {
			return User{}, err
		}
	} else {
		_, err = d.ExecContext(ctx,
			`UPDATE users SET name = ?, email = ? WHERE id = ?`, name, email, id)
		if err != nil {
			return User{}, err
		}
	}
	return d.UserByID(ctx, id)
}

func (d *DB) DeleteAdmin(ctx context.Context, id int64) (int64, error) {
	res, err := d.ExecContext(ctx, `DELETE FROM users WHERE id = ? AND role = 'admin'`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

var ErrEmailTaken = fmt.Errorf("email already exists")
