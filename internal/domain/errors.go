package domain

import "errors"

var (
	ErrNotFound          = errors.New("запись не найдена")
	ErrUnauthorized = errors.New("неавторизованный доступ")
	ErrForbidden         = errors.New("недостаточно прав для выполнения действия")
	ErrValidation = errors.New("ошибка валидации данных")
	ErrDuplicatePendingRequest = errors.New("такая заявка на обзежитие уже на рассмотрении")
	ErrInvalidState = errors.New("операция недопустима в текущем состоянии")
	ErrInvalidCredentials = errors.New("неверные данные авторизации")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field != "" {
		return e.Field + ": " + e.Message
	}
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

func NewValidationError(field, message string) error {
	return &ValidationError{
		Field:   field,
		Message: message,
	}
}