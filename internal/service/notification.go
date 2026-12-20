package service

import (
	"context"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/repository"
)

type NotificationService struct {
	notifRepo *repository.NotificationRepository
}

func NewNotificationService(notifRepo *repository.NotificationRepository) *NotificationService {
	return &NotificationService{notifRepo: notifRepo}
}

func (s *NotificationService) List(ctx context.Context, actor *domain.User, limit int) ([]domain.Notification, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized
	}
	return s.notifRepo.ListByUser(ctx, actor.ID, limit)
}

func (s *NotificationService) UnreadCount(ctx context.Context, actor *domain.User) (int64, error) {
	if actor == nil {
		return 0, nil
	}
	return s.notifRepo.CountUnread(ctx, actor.ID)
}

func (s *NotificationService) MarkAllRead(ctx context.Context, actor *domain.User) error {
	if actor == nil {
		return domain.ErrUnauthorized
	}
	return s.notifRepo.MarkAllRead(ctx, actor.ID)
}