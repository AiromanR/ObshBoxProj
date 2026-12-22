package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/repository"
	"obshboxproj/internal/storage"
)

type TxRunner interface {
	InTx(ctx context.Context, fn func(q repository.Querier) error) error
}

type DormitoryService struct {
	tx        TxRunner
	dormRepo  *repository.DormitoryRepository
	userRepo  *repository.UserRepository
	notifRepo *repository.NotificationRepository
	files     storage.FileStorage
}

func NewDormitoryService(tx TxRunner, dormRepo *repository.DormitoryRepository, userRepo *repository.UserRepository, notifRepo *repository.NotificationRepository, files storage.FileStorage) *DormitoryService {
	return &DormitoryService{tx: tx, dormRepo: dormRepo, userRepo: userRepo, notifRepo: notifRepo, files: files}
}

func (s *DormitoryService) List(ctx context.Context) ([]domain.Dormitory, error) {
	return s.dormRepo.List(ctx)
}

func (s *DormitoryService) Search(ctx context.Context, query string) ([]domain.Dormitory, error) {
	return s.dormRepo.Search(ctx, strings.TrimSpace(query))
}

func (s *DormitoryService) SearchCatalog(ctx context.Context, query string) ([]domain.Dormitory, error) {
	return s.dormRepo.SearchLimit(ctx, strings.TrimSpace(query), 200)
}

func (s *DormitoryService) Get(ctx context.Context, id int64) (*domain.Dormitory, error) {
	if id <= 0 {
		return nil, domain.ErrNotFound
	}
	return s.dormRepo.GetByID(ctx, id)
}

func (s *DormitoryService) SetDefaultDormitory(ctx context.Context, actor *domain.User, dormID *int64) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	if dormID != nil {
		if _, err := s.dormRepo.GetByID(ctx, *dormID); err != nil {
			return err
		}
	}
	return s.userRepo.SetDefaultDormitory(ctx, actor.ID, dormID)
}

func (s *DormitoryService) AckDormPopup(ctx context.Context, actor *domain.User, dormID *int64) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	if dormID != nil {
		if _, err := s.dormRepo.GetByID(ctx, *dormID); err != nil {
			return err
		}
		if err := s.userRepo.SetDefaultDormitory(ctx, actor.ID, dormID); err != nil {
			return err
		}
	}
	return s.userRepo.SetDormPopupShown(ctx, actor.ID, true)
}

func (s *DormitoryService) SubmitRequest(ctx context.Context, actor *domain.User, in domain.DormitoryRequestInput, photo *UploadedPhoto) (int64, error) {
	if actor == nil {
		return 0, domain.ErrUnauthorized
	}
	if err := validateDormFields(in.Name, in.Address, in.University); err != nil {
		return 0, err
	}

	var savedPath string
	if photo != nil && s.files != nil {
		path, err := s.files.SaveImage(ctx, photo.Reader, photo.Size)
		if err != nil {
			if errors.Is(err, storage.ErrTooLarge) || errors.Is(err, storage.ErrUnsupportedFormat) {
				return 0, domain.NewValidationError("photo", err.Error())
			}
			return 0, err
		}
		savedPath = path
	}

	id, err := s.dormRepo.CreateRequest(ctx, actor.ID, domain.DormitoryRequestInput{
		Name:       strings.TrimSpace(in.Name),
		Address:    strings.TrimSpace(in.Address),
		University: strings.TrimSpace(in.University),
		PhotoURL:   savedPath,
	})
	if err != nil {
		if savedPath != "" && s.files != nil {
			_ = s.files.Delete(ctx, savedPath)
		}
		return 0, err
	}
	return id, nil
}

func (s *DormitoryService) ListRequests(ctx context.Context, actor *domain.User, status *domain.RequestStatus) ([]domain.DormitoryRequest, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if status != nil && !status.IsValid() {
		return nil, domain.NewValidationError("status", "некорректный статус заявки")
	}
	return s.dormRepo.ListRequests(ctx, status)
}

func (s *DormitoryService) PendingCount(ctx context.Context, actor *domain.User) (int64, error) {
	if err := requireAdmin(actor); err != nil {
		return 0, err
	}
	return s.dormRepo.CountPendingRequests(ctx)
}

func (s *DormitoryService) ApproveRequest(ctx context.Context, actor *domain.User, requestID int64, adminComment string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(q repository.Querier) error {
		dormTx := repository.NewDormitoryRepository(q)
		notifTx := repository.NewNotificationRepository(q)

		req, err := dormTx.GetRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		updated, err := dormTx.ReviewRequest(ctx, requestID, domain.RequestApproved, adminComment)
		if err != nil {
			return err
		}
		if !updated {
			return fmt.Errorf("%w: заявка уже рассмотрена", domain.ErrInvalidState)
		}
		dormID, err := dormTx.Create(ctx, req.Name, req.Address, req.University, req.PhotoURL)
		if err != nil {
			return err
		}
		msg := fmt.Sprintf("Ваша заявка на общежитие «%s» одобрена. Оно появилось в общем каталоге под номером %d.", req.Name, dormID)
		if c := strings.TrimSpace(adminComment); c != "" {
			msg += " Комментарий администратора: " + c
		}
		return notifTx.Create(ctx, req.UserID, msg)
	})
}
func (s *DormitoryService) RejectRequest(ctx context.Context, actor *domain.User, requestID int64, adminComment string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	if strings.TrimSpace(adminComment) == "" {
		return domain.NewValidationError("admin_comment", "при отклонении укажите причину в комментарии")
	}
	return s.tx.InTx(ctx, func(q repository.Querier) error {
		dormTx := repository.NewDormitoryRepository(q)
		notifTx := repository.NewNotificationRepository(q)

		req, err := dormTx.GetRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		updated, err := dormTx.ReviewRequest(ctx, requestID, domain.RequestRejected, adminComment)
		if err != nil {
			return err
		}
		if !updated {
			return fmt.Errorf("%w: заявка уже рассмотрена", domain.ErrInvalidState)
		}
		msg := fmt.Sprintf("Заявка на общежитие «%s» отклонена. Комментарий администратора: %s", req.Name, strings.TrimSpace(adminComment))
		return notifTx.Create(ctx, req.UserID, msg)
	})
}

func (s *DormitoryService) CreateDormitory(ctx context.Context, actor *domain.User, name, address, university string, photo *UploadedPhoto) (int64, error) {
	if err := requireAdmin(actor); err != nil {
		return 0, err
	}
	if err := validateDormFields(name, address, university); err != nil {
		return 0, err
	}
	photoURL, err := s.saveDormPhoto(ctx, photo)
	if err != nil {
		return 0, err
	}
	id, err := s.dormRepo.Create(ctx, strings.TrimSpace(name), strings.TrimSpace(address), strings.TrimSpace(university), photoURL)
	if err != nil && photoURL != "" && s.files != nil {
		_ = s.files.Delete(ctx, photoURL)
	}
	return id, err
}

func (s *DormitoryService) UpdateDormitory(ctx context.Context, actor *domain.User, id int64, name, address, university string, photo *UploadedPhoto) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	if err := validateDormFields(name, address, university); err != nil {
		return err
	}
	current, err := s.dormRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	photoURL := current.PhotoURL
	if photo != nil && s.files != nil {
		newPath, err := s.saveDormPhoto(ctx, photo)
		if err != nil {
			return err
		}
		photoURL = newPath
	}
	if err := s.dormRepo.Update(ctx, id, strings.TrimSpace(name), strings.TrimSpace(address), strings.TrimSpace(university), photoURL); err != nil {
		if photo != nil && photoURL != current.PhotoURL && s.files != nil {
			_ = s.files.Delete(ctx, photoURL)
		}
		return err
	}
	if photoURL != current.PhotoURL && s.files != nil && strings.HasPrefix(current.PhotoURL, "/uploads/") && !strings.HasPrefix(current.PhotoURL, "/uploads/seed/") {
		_ = s.files.Delete(ctx, current.PhotoURL)
	}
	return nil
}

func (s *DormitoryService) saveDormPhoto(ctx context.Context, photo *UploadedPhoto) (string, error) {
	if photo == nil || s.files == nil {
		return "", nil
	}
	path, err := s.files.SaveImage(ctx, photo.Reader, photo.Size)
	if err != nil {
		if errors.Is(err, storage.ErrTooLarge) || errors.Is(err, storage.ErrUnsupportedFormat) {
			return "", domain.NewValidationError("photo", err.Error())
		}
		return "", err
	}
	return path, nil
}

func (s *DormitoryService) DeleteDormitory(ctx context.Context, actor *domain.User, id int64) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	return s.dormRepo.Delete(ctx, id)
}

func validateDormFields(name, address, university string) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(name)); n < 3 || n > 150 {
		return domain.NewValidationError("name", "название общежития должно быть от 3 до 150 символов")
	}
	if a := utf8.RuneCountInString(strings.TrimSpace(address)); a < 5 || a > 255 {
		return domain.NewValidationError("address", "укажите корректный адрес (от 5 до 255 символов)")
	}
	if u := utf8.RuneCountInString(strings.TrimSpace(university)); u < 2 || u > 200 {
		return domain.NewValidationError("university", "укажите образовательную организацию")
	}
	return nil
}