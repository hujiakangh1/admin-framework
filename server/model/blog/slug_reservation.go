package blog

// Reservations survive soft deletion so an old public URL cannot change owner.
type SlugReservation struct {
	Slug         string `gorm:"primaryKey;size:120"`
	ResourceType string `gorm:"size:16;not null"`
	ResourceID   uint   `gorm:"not null"`
}

func (SlugReservation) TableName() string { return "blog_slug_reservations" }
