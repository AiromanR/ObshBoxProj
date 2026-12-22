package service

import (
	"context"
	"errors"
	"testing"

	"obshboxproj/internal/domain"
)

type stubDormLookup struct{}

func (stubDormLookup) GetByID(_ context.Context, id int64) (*domain.Dormitory, error) {
	return &domain.Dormitory{ID: id, Name: "Общежитие №2"}, nil
}

func TestValidateInputPriceRules(t *testing.T) {
	svc := &ListingService{dormRepo: stubDormLookup{}, maxPhotos: 5}
	validTitle := "Чайник Bosch"
	validDesc := "Исправен, белый цвет, встреча в холле."

	cases := []struct {
		name    string
		deal    domain.DealType
		price   *float64
		wantErr bool
	}{
		{"продажа с ценой", domain.DealSale, fptr(1500), false},
		{"аренда за день", domain.DealRent, fptr(200), false},
		{"дар без цены", domain.DealFree, nil, false},
		{"бартер без цены", domain.DealBarter, nil, false},
		{"продажа без цены", domain.DealSale, nil, true},
		{"продажа с нулевой ценой", domain.DealSale, fptr(0), true},
		{"аренда с отрицательной ценой", domain.DealRent, fptr(-10), true},
		{"дар с указанной ценой", domain.DealFree, fptr(100), true},
		{"бартер с нулевой ценой", domain.DealBarter, fptr(0), true},
		{"превышение NUMERIC(10,2)", domain.DealSale, fptr(100000000), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.validateInput(context.Background(), domain.ListingInput{
				Title: validTitle, Description: validDesc, DealType: tc.deal, Price: tc.price,
				CategoryID: 1, DormitoryID: 1,
			})
			if tc.wantErr {
				if !errors.Is(err, domain.ErrValidation) {
					t.Fatalf("ожидалась ошибка валидации, получено: %v", err)
				}
			} else if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
		})
	}
}

func TestValidateInputLengthsAndEnums(t *testing.T) {
	svc := &ListingService{dormRepo: stubDormLookup{}, maxPhotos: 5}
	base := domain.ListingInput{
		Title: "Стол", Description: "Небольшой стол с ящиком.", DealType: domain.DealSale,
		Price: fptr(500), CategoryID: 1, DormitoryID: 1,
	}

	shortTitle := base
	shortTitle.Title = "Ст"
	if err := svc.validateInput(context.Background(), shortTitle); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("короткое название должно отклоняться: %v", err)
	}

	badDeal := base
	badDeal.DealType = "exchange"
	if err := svc.validateInput(context.Background(), badDeal); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("неизвестный тип сделки должен отклоняться: %v", err)
	}
}

func fptr(v float64) *float64 { return &v }