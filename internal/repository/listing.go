package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"obshboxproj/internal/domain"
)

type ListingRepository struct {
	db Querier
}

func NewListingRepository(db Querier) *ListingRepository {
	return &ListingRepository{db: db}
}

const listingColumns = `l.id, l.author_id, l.dormitory_id, l.category_id, l.title, l.description,
	l.deal_type, l.price, l.status, l.created_at, l.updated_at,
	u.full_name, u.vk_id, d.name, d.address, c.name, c.slug`

func scanListing(row pgx.Row) (*domain.Listing, error) {
	var l domain.Listing
	err := row.Scan(&l.ID, &l.AuthorID, &l.DormitoryID, &l.CategoryID, &l.Title, &l.Description,
		&l.DealType, &l.Price, &l.Status, &l.CreatedAt, &l.UpdatedAt,
		&l.AuthorName, &l.AuthorVKID, &l.DormName, &l.DormAddress, &l.CategoryName, &l.CategorySlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *ListingRepository) Search(ctx context.Context, f domain.ListingFilter) (*domain.ListingPage, error) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if f.DormitoryID != nil {
		conds = append(conds, `l.dormitory_id = `+arg(*f.DormitoryID))
	}
	if f.AuthorID != nil {
		conds = append(conds, `l.author_id = `+arg(*f.AuthorID))
	}
	if f.CategoryID != nil {
		conds = append(conds, `l.category_id = `+arg(*f.CategoryID))
	}
	if f.DealType != nil && f.DealType.IsValid() {
		conds = append(conds, `l.deal_type = `+arg(*f.DealType))
	}
	if f.MinPrice != nil {
		conds = append(conds, `l.price >= `+arg(*f.MinPrice))
	}
	if f.MaxPrice != nil {
		conds = append(conds, `l.price <= `+arg(*f.MaxPrice))
	}
	if len(f.Statuses) > 0 {
		conds = append(conds, `l.status = ANY(`+arg(f.Statuses)+`)`)
	} else if !f.IncludeRemoved {
		conds = append(conds, `l.status = 'active'`)
	}

	if q := strings.TrimSpace(f.Query); q != "" {
		lowerQ := strings.ToLower(q)
		p1 := arg(lowerQ)
		p2 := arg(lowerQ)
		conds = append(conds, fmt.Sprintf(
			`(l.search_vector @@ plainto_tsquery('russian', %s)
			   OR lower(l.title) %% %s OR lower(l.description) %% %s
			   OR lower(l.title) LIKE '%%' || %s || '%%'
			   OR lower(l.description) LIKE '%%' || %s || '%%')`,
			p1, p2, p2, p2, p2))
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	orderBy := `l.created_at DESC, l.id DESC`
	switch f.Sort {
	case domain.SortOldest:
		orderBy = `l.created_at ASC, l.id ASC`
	case domain.SortPriceAsc:
		orderBy = `l.price ASC NULLS LAST, l.id ASC`
	case domain.SortPriceDesc:
		orderBy = `l.price DESC NULLS LAST, l.id DESC`
	}

	perPage := f.PerPage
	if perPage < 1 || perPage > 50 {
		perPage = 12
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * perPage

	query := fmt.Sprintf(`
		SELECT `+listingColumns+`,
			COALESCE((SELECT p.file_path FROM listing_photos p
			          WHERE p.listing_id = l.id ORDER BY p.sort_order ASC, p.id ASC LIMIT 1), '') AS cover_photo,
			COUNT(*) OVER() AS total_count
		FROM listings l
		JOIN users u ON u.id = l.author_id
		JOIN dormitories d ON d.id = l.dormitory_id
		JOIN categories c ON c.id = l.category_id
		%s
		ORDER BY %s
		LIMIT %s OFFSET %s`, where, orderBy, arg(perPage), arg(offset))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.Listing
	var total int64
	for rows.Next() {
		var l domain.Listing
		var coverPhoto string
		if err := rows.Scan(&l.ID, &l.AuthorID, &l.DormitoryID, &l.CategoryID, &l.Title, &l.Description,
			&l.DealType, &l.Price, &l.Status, &l.CreatedAt, &l.UpdatedAt,
			&l.AuthorName, &l.AuthorVKID, &l.DormName, &l.DormAddress, &l.CategoryName, &l.CategorySlug,
			&coverPhoto, &total); err != nil {
			return nil, err
		}
		if coverPhoto != "" {
			l.Photos = []domain.ListingPhoto{{ListingID: l.ID, FilePath: coverPhoto}}
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.Listing{}
	}

	totalPages := int((total + int64(perPage) - 1) / int64(perPage))
	if totalPages == 0 {
		totalPages = 1
	}
	return &domain.ListingPage{
		Items:      items,
		Total:      total,
		Page:       page,
		PerPage:    perPage,
		TotalPages: totalPages,
	}, nil
}

func (r *ListingRepository) GetByID(ctx context.Context, id int64) (*domain.Listing, error) {
	l, err := scanListing(r.db.QueryRow(ctx, `
		SELECT `+listingColumns+`
		FROM listings l
		JOIN users u ON u.id = l.author_id
		JOIN dormitories d ON d.id = l.dormitory_id
		JOIN categories c ON c.id = l.category_id
		WHERE l.id = $1`, id))
	if err != nil {
		return nil, err
	}
	photos, err := r.GetPhotos(ctx, id)
	if err != nil {
		return nil, err
	}
	l.Photos = photos
	return l, nil
}

func (r *ListingRepository) Create(ctx context.Context, authorID int64, in domain.ListingInput) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO listings (author_id, dormitory_id, category_id, title, description, deal_type, price)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		authorID, in.DormitoryID, in.CategoryID, in.Title, in.Description, in.DealType, in.Price).Scan(&id)
	return id, err
}

func (r *ListingRepository) Update(ctx context.Context, id int64, in domain.ListingInput) error {
	_, err := r.db.Exec(ctx, `
		UPDATE listings
		SET dormitory_id = $2, category_id = $3, title = $4, description = $5,
		    deal_type = $6, price = $7, updated_at = NOW()
		WHERE id = $1`,
		id, in.DormitoryID, in.CategoryID, in.Title, in.Description, in.DealType, in.Price)
	return err
}

func (r *ListingRepository) UpdateStatus(ctx context.Context, id int64, status domain.ListingStatus) error {
	_, err := r.db.Exec(ctx,
		`UPDATE listings SET status = $2, updated_at = NOW() WHERE id = $1`, id, status)
	return err
}

func (r *ListingRepository) Delete(ctx context.Context, id int64) ([]string, error) {
	paths, err := r.DeletePhotos(ctx, id)
	if err != nil {
		return nil, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM listings WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}
	return paths, nil
}

func (r *ListingRepository) GetPhotos(ctx context.Context, listingID int64) ([]domain.ListingPhoto, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, listing_id, file_path, sort_order
		FROM listing_photos WHERE listing_id = $1
		ORDER BY sort_order ASC, id ASC`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ListingPhoto
	for rows.Next() {
		var p domain.ListingPhoto
		if err := rows.Scan(&p.ID, &p.ListingID, &p.FilePath, &p.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ListingRepository) AddPhotos(ctx context.Context, listingID int64, paths []string) error {
	for i, path := range paths {
		_, err := r.db.Exec(ctx, `
			INSERT INTO listing_photos (listing_id, file_path, sort_order)
			VALUES ($1, $2, COALESCE((SELECT MAX(sort_order) + 1 FROM listing_photos WHERE listing_id = $1), 0) + $3)`,
			listingID, path, i)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *ListingRepository) DeletePhotoByID(ctx context.Context, listingID, photoID int64) (string, error) {
	var filePath string
	err := r.db.QueryRow(ctx, `
		DELETE FROM listing_photos
		WHERE id = $1 AND listing_id = $2
		RETURNING file_path`, photoID, listingID).Scan(&filePath)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, err = r.db.Exec(ctx, `
		UPDATE listing_photos
		SET sort_order = sub.new_order
		FROM (
			SELECT id, ROW_NUMBER() OVER (ORDER BY sort_order ASC, id ASC) - 1 AS new_order
			FROM listing_photos WHERE listing_id = $1
		) AS sub
		WHERE listing_photos.id = sub.id AND listing_photos.listing_id = $1`, listingID)
	return filePath, err
}

func (r *ListingRepository) DeletePhotos(ctx context.Context, listingID int64) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`DELETE FROM listing_photos WHERE listing_id = $1 RETURNING file_path`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

func (r *ListingRepository) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, slug FROM categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}