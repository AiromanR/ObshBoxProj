package domain

type Role string

const (
	RoleUser  Role = "user"
	RoleModerator Role = "moderator"
	RoleAdmin Role = "admin"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleUser, RoleModerator, RoleAdmin:
		return true
	default:
		return false
	}
}

func (r Role) IsStaff() bool {
	return r == RoleModerator || r == RoleAdmin
}

type DealType string

const (
	DealSale   DealType = "sale"
	DealFree   DealType = "free"
	DealBarter DealType = "barter"
	DealRent   DealType = "rent"
)

func (d DealType) IsValid() bool {
	switch d {
	case DealSale, DealFree, DealBarter, DealRent:
		return true
	default:
		return false
	}
}

func (d DealType) RequiresPrice() bool {
	return d == DealSale || d == DealRent
}

func (d DealType) Label() string {
	switch d {
	case DealSale:
		return "Продажа"
	case DealFree:
		return "Даром"
	case DealBarter:
		return "Бартер"
	case DealRent:
		return "Аренда"
	default:
		return string(d)
	}
}

type ListingStatus string

const (
	StatusActive   ListingStatus = "active"
	StatusReserved ListingStatus = "reserved"
	StatusCompleted ListingStatus = "completed"
	StatusRemoved ListingStatus = "removed"
)

func (s ListingStatus) IsValid() bool {
	switch s {
	case StatusActive, StatusReserved, StatusCompleted, StatusRemoved:
		return true
	default:
		return false
	}
}

func (s ListingStatus) Label() string {
	switch s {
	case StatusActive:
		return "Активно"
	case StatusReserved:
		return "Забронировано"
	case StatusCompleted:
		return "Завершено"
	case StatusRemoved:
		return "Снято с публикации"
	default:
		return string(s)
	}
}

type RequestStatus string

const (
	RequestPending  RequestStatus = "pending"
	RequestApproved RequestStatus = "approved"
	RequestRejected RequestStatus = "rejected"
)

func (s RequestStatus) IsValid() bool {
	switch s {
	case RequestPending, RequestApproved, RequestRejected:
		return true
	default:
		return false
	}
}

func (s RequestStatus) Label() string {
	switch s {
	case RequestPending:
		return "На проверке"
	case RequestApproved:
		return "Одобрена"
	case RequestRejected:
		return "Отклонена"
	default:
		return string(s)
	}
}
