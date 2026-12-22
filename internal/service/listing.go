package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/repository"
	"obshboxproj/internal/storage"
)

type UploadedPhoto struct {
	Reader io.Reader
	Size   int64
}

type DormitoryLookup interface {
	GetByID(ctx context.Context, id int64) (*domain.Dormitory, error)
}

type ListingService struct {
	tx        TxRunner
	listRepo  *repository.ListingRepository
	dormRepo  DormitoryLookup
	notifRepo *repository.NotificationRepository
	files     storage.FileStorage
	maxPhotos int
}

func NewListingService(tx TxRunner, listRepo *repository.ListingRepository, dormRepo *repository.DormitoryRepository, notifRepo *repository.NotificationRepository, files storage.FileStorage, maxPhotos int) *ListingService {
	return &ListingService{tx: tx, listRepo: listRepo, dormRepo: dormRepo, notifRepo: notifRepo, files: files, maxPhotos: maxPhotos}
}

func (s *ListingService) ListFeed(ctx context.Context, f domain.ListingFilter) (*domain.ListingPage, error) {
	if f.Sort == "" {
		f.Sort = domain.SortNewest
	}
	if !f.Sort.IsValid() {
		f.Sort = domain.SortNewest
	}
	if f.DealType != nil && !f.DealType.IsValid() {
		return nil, domain.NewValidationError("deal_type", "неизвестный тип сделки")
	}
	if (f.MinPrice != nil && *f.MinPrice < 0) || (f.MaxPrice != nil && *f.MaxPrice < 0) {
		return nil, domain.NewValidationError("price", "цена в фильтре не может быть отрицательной")
	}
	if f.MinPrice != nil && f.MaxPrice != nil && *f.MinPrice > *f.MaxPrice {
		return nil, domain.NewValidationError("price", "нижняя граница цены больше верхней")
	}
	return s.listRepo.Search(ctx, f)
}

func (s *ListingService) GetDetails(ctx context.Context, viewer *domain.User, id int64) (*domain.Listing, error) {
	l, err := s.listRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if l.Status == domain.StatusRemoved && !canViewRemoved(viewer, l) {
		return nil, domain.ErrNotFound
	}
	return l, nil
}

func (s *ListingService) Create(ctx context.Context, actor *domain.User, in domain.ListingInput, photos []UploadedPhoto) (int64, error) {
	if actor == nil {
		return 0, domain.ErrUnauthorized
	}
	if err := s.validateInput(ctx, in); err != nil {
		return 0, err
	}
	if len(photos) > s.maxPhotos {
		return 0, domain.NewValidationError("photos", fmt.Sprintf("можно загрузить не более %d фотографий", s.maxPhotos))
	}

	savedPaths, err := s.savePhotos(ctx, photos)
	if err != nil {
		return 0, err
	}

	var listingID int64
	err = s.tx.InTx(ctx, func(q repository.Querier) error {
		ltx := repository.NewListingRepository(q)
		id, err := ltx.Create(ctx, actor.ID, in)
		if err != nil {
			return err
		}
		if len(savedPaths) > 0 {
			if err := ltx.AddPhotos(ctx, id, savedPaths); err != nil {
				return err
			}
		}
		listingID = id
		return nil
	})
	if err != nil {
		s.deleteFiles(ctx, savedPaths)
		return 0, mapListingDBError(err)
	}
	return listingID, nil
}

func (s *ListingService) Update(ctx context.Context, actor *domain.User, id int64, in domain.ListingInput, photos []UploadedPhoto) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	current, err := s.listRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if current.AuthorID != actor.ID {
		return domain.ErrForbidden
	}
	if err := s.validateInput(ctx, in); err != nil {
		return err
	}
	if len(current.Photos)+len(photos) > s.maxPhotos {
		return domain.NewValidationError("photos", fmt.Sprintf("всего в галерее может быть не более %d фотографий", s.maxPhotos))
	}

	savedPaths, err := s.savePhotos(ctx, photos)
	if err != nil {
		return err
	}
	err = s.tx.InTx(ctx, func(q repository.Querier) error {
		ltx := repository.NewListingRepository(q)
		if err := ltx.Update(ctx, id, in); err != nil {
			return err
		}
		if len(savedPaths) > 0 {
			return ltx.AddPhotos(ctx, id, savedPaths)
		}
		return nil
	})
	if err != nil {
		s.deleteFiles(ctx, savedPaths)
		return mapListingDBError(err)
	}
	return nil
}

func (s *ListingService) DeletePhoto(ctx context.Context, actor *domain.User, listingID, photoID int64) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	l, err := s.listRepo.GetByID(ctx, listingID)
	if err != nil {
		return err
	}
	if l.AuthorID != actor.ID {
		return domain.ErrForbidden
	}
	var target string
	err = s.tx.InTx(ctx, func(q repository.Querier) error {
		var err error
		target, err = repository.NewListingRepository(q).DeletePhotoByID(ctx, listingID, photoID)
		return err
	})
	if err != nil {
		return err
	}
	return s.files.Delete(ctx, target)
}

func (s *ListingService) ChangeStatus(ctx context.Context, actor *domain.User, id int64, newStatus domain.ListingStatus) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	if !newStatus.IsValid() {
		return domain.NewValidationError("status", "некорректный статус объявления")
	}
	l, err := s.listRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if l.Status == newStatus {
		return nil
	}

	isOwner := l.AuthorID == actor.ID
	isStaff := actor.Role.IsStaff()
	if !isOwner && !isStaff {
		return domain.ErrForbidden
	}
	if newStatus == domain.StatusRemoved || l.Status == domain.StatusRemoved {
		if !isStaff {
			return domain.ErrForbidden
		}
	}

	return s.tx.InTx(ctx, func(q repository.Querier) error {
		ltx := repository.NewListingRepository(q)
		notifTx := repository.NewNotificationRepository(q)
		if err := ltx.UpdateStatus(ctx, id, newStatus); err != nil {
			return err
		}
		if isStaff && !isOwner && newStatus == domain.StatusRemoved {
			msg := fmt.Sprintf("Объявление «%s» снято с публикации модератором за нарушение правил платформы.", l.Title)
			return notifTx.Create(ctx, l.AuthorID, msg)
		}
		return nil
	})
}

func (s *ListingService) Delete(ctx context.Context, actor *domain.User, id int64) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	l, err := s.listRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if l.AuthorID != actor.ID && !actor.Role.IsStaff() {
		return domain.ErrForbidden
	}
	paths, err := s.listRepo.Delete(ctx, id)
	if err != nil {
		return err
	}
	s.deleteFiles(ctx, paths)
	return nil
}

func (s *ListingService) Categories(ctx context.Context) ([]domain.Category, error) {
	return s.listRepo.ListCategories(ctx)
}

func (s *ListingService) validateInput(ctx context.Context, in domain.ListingInput) error {
	if t := utf8.RuneCountInString(strings.TrimSpace(in.Title)); t < 3 || t > 150 {
		return domain.NewValidationError("title", "название должно содержать от 3 до 150 символов")
	}
	if d := utf8.RuneCountInString(strings.TrimSpace(in.Description)); d < 10 || d > 5000 {
		return domain.NewValidationError("description", "описание должно содержать от 10 до 5000 символов")
	}
	if !in.DealType.IsValid() {
		return domain.NewValidationError("deal_type", "выберите корректный тип сделки")
	}
	if in.DealType.RequiresPrice() {
		if in.Price == nil || math.IsNaN(*in.Price) || math.IsInf(*in.Price, 0) || *in.Price <= 0 || *in.Price > 99999999.99 {
			return domain.NewValidationError("price", "для продажи и аренды укажите цену больше 0 и до 99 999 999,99 ₽")
		}
	} else if in.Price != nil {
		return domain.NewValidationError("price", "для дарения и бартера цена не указывается")
	}
	if in.CategoryID <= 0 {
		return domain.NewValidationError("category_id", "выберите категорию")
	}
	if in.DormitoryID <= 0 {
		return domain.NewValidationError("dormitory_id", "выберите общежитие")
	}
	if _, err := s.dormRepo.GetByID(ctx, in.DormitoryID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NewValidationError("dormitory_id", "выбранное общежитие отсутствует в каталоге")
		}
		return err
	}
	return nil
}

func (s *ListingService) savePhotos(ctx context.Context, photos []UploadedPhoto) ([]string, error) {
	var saved []string
	for _, p := range photos {
		path, err := s.files.SaveImage(ctx, p.Reader, p.Size)
		if err != nil {
			s.deleteFiles(ctx, saved)
			if errors.Is(err, storage.ErrTooLarge) || errors.Is(err, storage.ErrUnsupportedFormat) {
				return nil, domain.NewValidationError("photos", err.Error())
			}
			return nil, err
		}
		saved = append(saved, path)
	}
	return saved, nil
}

func (s *ListingService) deleteFiles(ctx context.Context, paths []string) {
	for _, p := range paths {
		_ = s.files.Delete(ctx, p)
	}
}

func canViewRemoved(viewer *domain.User, l *domain.Listing) bool {
	if viewer == nil {
		return false
	}
	return viewer.ID == l.AuthorID || viewer.Role.IsStaff()
}

func mapListingDBError(err error) error {
	switch {
	case repository.IsForeignKeyViolation(err):
		return domain.NewValidationError("category_id", "категория или общежитие не существует")
	case repository.IsCheckViolation(err):
		return domain.NewValidationError("price", "цена противоречит типу сделки")
	default:
		return err
	}
}