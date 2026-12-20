package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"obshboxproj/internal/domain"
)

type UserRepository struct {
	db Querier
}

func NewUserRepository(db Querier) *UserRepository {
	return &UserRepository{db: db}
}

const userColumns = `id, vk_id, full_name, COALESCE(avatar_url, ''), role, default_dormitory_id, dorm_popup_shown, created_at`

func scanUser(row pgx.Row) (*domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.VKID, &u.FullName, &u.AvatarURL, &u.Role,
		&u.DefaultDormitoryID, &u.DormPopupShown, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepository) UpsertByVKID(ctx context.Context, vkID int64, fullName, avatarURL string) (*domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, `
		INSERT INTO users (vk_id, full_name, avatar_url)
		VALUES ($1, $2, NULLIF($3, ''))
		ON CONFLICT (vk_id) DO UPDATE
		SET avatar_url = COALESCE(EXCLUDED.avatar_url, users.avatar_url)
		RETURNING `+userColumns, vkID, fullName, avatarURL))
}

func (r *UserRepository) UpdateProfile(ctx context.Context, userID int64, fullName string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET full_name = $2 WHERE id = $1`, userID, fullName)
	return err
}

func (r *UserRepository) SetDefaultDormitory(ctx context.Context, userID int64, dormitoryID *int64) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET default_dormitory_id = $2 WHERE id = $1`, userID, dormitoryID)
	return err
}

func (r *UserRepository) SetDormPopupShown(ctx context.Context, userID int64, shown bool) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET dorm_popup_shown = $2 WHERE id = $1`, userID, shown)
	return err
}

func (r *UserRepository) ListByQuery(ctx context.Context, query string) ([]domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+userColumns+` FROM users
		WHERE ($1 = '' OR full_name ILIKE '%' || $1 || '%')
		ORDER BY CASE role WHEN 'admin' THEN 0 WHEN 'moderator' THEN 1 ELSE 2 END, id
		LIMIT 50`, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

func (r *UserRepository) SetRole(ctx context.Context, targetID int64, role domain.Role) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, targetID, role)
	return err
}

func (r *UserRepository) CountAdmins(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n)
	return n, err
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func IsForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func IsCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}