package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/repository"
)

type ProfileService struct {
	userRepo *repository.UserRepository
	listRepo *repository.ListingRepository
}

func NewProfileService(userRepo *repository.UserRepository, listRepo *repository.ListingRepository) *ProfileService {
	return &ProfileService{userRepo: userRepo, listRepo: listRepo}
}

func (s *ProfileService) UpdateName(ctx context.Context, actor *domain.User, fullName string) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	name := strings.TrimSpace(fullName)
	if n := utf8.RuneCountInString(name); n < 2 || n > 40 {
		return domain.NewValidationError("full_name", "имя должно содержать от 2 до 40 символов")
	}
	return s.userRepo.UpdateProfile(ctx, actor.ID, name)
}

func (s *ProfileService) MyListings(ctx context.Context, actor *domain.User, page int) (*domain.ListingPage, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized
	}
	return s.listRepo.Search(ctx, domain.ListingFilter{
		AuthorID:       &actor.ID,
		IncludeRemoved: true,
		Sort:           domain.SortNewest,
		Page:           page,
		PerPage:        12,
	})
}

func (s *ProfileService) ListUsers(ctx context.Context, actor *domain.User, query string) ([]domain.User, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	return s.userRepo.ListByQuery(ctx, query)
}

func (s *ProfileService) SetModeratorRole(ctx context.Context, actor *domain.User, targetID int64, makeModerator bool) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	if targetID == actor.ID {
		return fmt.Errorf("%w: нельзя изменить собственную роль", domain.ErrForbidden)
	}
	target, err := s.userRepo.GetByID(ctx, targetID)
	if err != nil {
		return err
	}
	newRole := domain.RoleUser
	if makeModerator {
		newRole = domain.RoleModerator
	}
	if target.Role == newRole {
		return nil
	}
	if target.Role == domain.RoleAdmin {
		count, err := s.userRepo.CountAdmins(ctx)
		if err != nil {
			return err
		}
		if count <= 1 {
			return fmt.Errorf("%w: нельзя снять права последнего администратора", domain.ErrForbidden)
		}
	}
	return s.userRepo.SetRole(ctx, targetID, newRole)
}

func requireAdmin(actor *domain.User) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	if actor.Role != domain.RoleAdmin {
		return domain.ErrForbidden
	}
	return nil
}