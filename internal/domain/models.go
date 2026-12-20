package domain

import "time"

type User struct {
	ID                 int64
	VKID               int64
	FullName           string
	AvatarURL          string
	Role               Role
	DefaultDormitoryID *int64
	DormPopupShown     bool
	CreatedAt          time.Time
}

type Dormitory struct {
	ID         int64
	Name       string
	Address    string
	University string
	PhotoURL   string
	CreatedAt  time.Time
}

type DormitoryRequest struct {
	ID           int64
	UserID       int64
	AuthorName   string
	Name         string
	Address      string
	University   string
	PhotoURL     string
	Status       RequestStatus
	AdminComment string
	CreatedAt    time.Time
	ReviewedAt   *time.Time
}

type Category struct {
	ID   int
	Name string
	Slug string
}

type Listing struct {
	ID          int64
	AuthorID    int64
	DormitoryID int64
	CategoryID  int
	Title       string
	Description string
	DealType    DealType
	Price       *float64
	Status      ListingStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time

	AuthorName   string
	AuthorVKID   int64
	DormName     string
	DormAddress  string
	CategoryName string
	CategorySlug string
	Photos       []ListingPhoto
}

type ListingPhoto struct {
	ID        int64
	ListingID int64
	FilePath  string
	SortOrder int
}

type Notification struct {
	ID        int64
	UserID    int64
	Message   string
	IsRead    bool
	CreatedAt time.Time
}

type SortOrder string

const (
	SortNewest    SortOrder = "newest"
	SortOldest    SortOrder = "oldest"
	SortPriceAsc  SortOrder = "price_asc"
	SortPriceDesc SortOrder = "price_desc"
)

func (s SortOrder) IsValid() bool {
	switch s {
	case SortNewest, SortOldest, SortPriceAsc, SortPriceDesc:
		return true
	default:
		return false
	}
}

type ListingFilter struct {
	DormitoryID    *int64
	AuthorID       *int64
	Query          string
	CategoryID     *int
	DealType       *DealType
	MinPrice       *float64
	MaxPrice       *float64
	IncludeRemoved bool
	Statuses       []ListingStatus
	Sort           SortOrder
	Page           int
	PerPage        int
}

type ListingPage struct {
	Items      []Listing
	Total      int64
	Page       int
	PerPage    int
	TotalPages int
}

type DormitoryRequestInput struct {
	Name       string
	Address    string
	University string
	PhotoURL   string
}

type ListingInput struct {
	DormitoryID int64
	CategoryID  int
	Title       string
	Description string
	DealType    DealType
	Price       *float64
}

type ModeratorCandidate struct {
	User
}