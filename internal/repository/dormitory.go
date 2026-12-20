package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"obshboxproj/internal/domain"
)

type DormitoryRepository struct {
	db Querier
}

func NewDormitoryRepository(db Querier) *DormitoryRepository {
	return &DormitoryRepository{db: db}
}

const dormColumns = `d.id, d.name, d.address, d.university, COALESCE(d.photo_url, ''), d.created_at`

func scanDorm(row pgx.Row) (*domain.Dormitory, error) {
	var d domain.Dormitory
	err := row.Scan(&d.ID, &d.Name, &d.Address, &d.University, &d.PhotoURL, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *DormitoryRepository) List(ctx context.Context) ([]domain.Dormitory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+dormColumns+`, COUNT(l.id) FILTER (WHERE l.status = 'active') AS active_count
		FROM dormitories d
		LEFT JOIN listings l ON l.dormitory_id = d.id
		GROUP BY d.id
		ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Dormitory
	for rows.Next() {
		var d domain.Dormitory
		var cnt int
		if err := rows.Scan(&d.ID, &d.Name, &d.Address, &d.University, &d.PhotoURL, &d.CreatedAt, &cnt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *DormitoryRepository) Search(ctx context.Context, query string) ([]domain.Dormitory, error) {
	return r.SearchLimit(ctx, query, 15)
}

func (r *DormitoryRepository) SearchLimit(ctx context.Context, query string, limit int) ([]domain.Dormitory, error) {
	if limit < 1 || limit > 500 {
		limit = 15
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+dormColumns+`
		FROM dormitories d
		WHERE ($1 = '' OR d.name ILIKE '%' || $1 || '%'
		       OR d.address ILIKE '%' || $1 || '%'
		       OR d.university ILIKE '%' || $1 || '%')
		ORDER BY d.name
		LIMIT $2`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Dormitory
	for rows.Next() {
		d, err := scanDorm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (r *DormitoryRepository) GetByID(ctx context.Context, id int64) (*domain.Dormitory, error) {
	return scanDorm(r.db.QueryRow(ctx,
		`SELECT `+dormColumns+` FROM dormitories d WHERE d.id = $1`, id))
}

func (r *DormitoryRepository) Create(ctx context.Context, name, address, university, photoURL string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO dormitories (name, address, university, photo_url)
		VALUES ($1, $2, $3, NULLIF($4, ''))
		RETURNING id`, name, address, university, photoURL).Scan(&id)
	return id, err
}

func (r *DormitoryRepository) Update(ctx context.Context, id int64, name, address, university, photoURL string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE dormitories
		SET name = $2, address = $3, university = $4, photo_url = NULLIF($5, '')
		WHERE id = $1`, id, name, address, university, photoURL)
	return err
}

func (r *DormitoryRepository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM dormitories WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (r *DormitoryRepository) CreateRequest(ctx context.Context, userID int64, in domain.DormitoryRequestInput) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO dormitory_requests (user_id, name, address, university, photo_url)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		RETURNING id`, userID, in.Name, in.Address, in.University, in.PhotoURL).Scan(&id)
	if IsUniqueViolation(err) {
		return 0, domain.ErrDuplicatePendingRequest
	}
	return id, err
}

const requestColumns = `r.id, r.user_id, u.full_name, r.name, r.address, r.university,
	COALESCE(r.photo_url, ''), r.status, COALESCE(r.admin_comment, ''), r.created_at, r.reviewed_at`

func scanRequest(row pgx.Row) (*domain.DormitoryRequest, error) {
	var req domain.DormitoryRequest
	err := row.Scan(&req.ID, &req.UserID, &req.AuthorName, &req.Name, &req.Address,
		&req.University, &req.PhotoURL, &req.Status, &req.AdminComment, &req.CreatedAt, &req.ReviewedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *DormitoryRepository) GetRequestByID(ctx context.Context, id int64) (*domain.DormitoryRequest, error) {
	return scanRequest(r.db.QueryRow(ctx, `
		SELECT `+requestColumns+`
		FROM dormitory_requests r JOIN users u ON u.id = r.user_id
		WHERE r.id = $1`, id))
}

func (r *DormitoryRepository) ListRequests(ctx context.Context, status *domain.RequestStatus) ([]domain.DormitoryRequest, error) {
	query := `SELECT ` + requestColumns + `
		FROM dormitory_requests r JOIN users u ON u.id = r.user_id
		WHERE ($1::request_status IS NULL OR r.status = $1)
		ORDER BY r.created_at DESC LIMIT 100`
	var arg any
	if status != nil {
		arg = *status
	}
	rows, err := r.db.Query(ctx, query, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.DormitoryRequest
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *req)
	}
	return out, rows.Err()
}

func (r *DormitoryRepository) CountPendingRequests(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM dormitory_requests WHERE status = 'pending'`).Scan(&n)
	return n, err
}

func (r *DormitoryRepository) ReviewRequest(ctx context.Context, id int64, status domain.RequestStatus, adminComment string) (bool, error) {
	var reviewedAt *time.Time
	err := r.db.QueryRow(ctx, `
		UPDATE dormitory_requests
		SET status = $2, admin_comment = NULLIF($3, ''), reviewed_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING reviewed_at`, id, status, strings.TrimSpace(adminComment)).Scan(&reviewedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}