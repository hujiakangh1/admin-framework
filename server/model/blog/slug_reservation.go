package blog

type SlugReservation struct {
	Slug         string `gorm:"primaryKey;size:120;comment:全局永久占用的slug"`
	ResourceType string `gorm:"size:16;not null;comment:article或case"`
	ResourceID   uint   `gorm:"not null;comment:资源ID"`
}

func (SlugReservation) TableName() string {
	return "blog_slug_reservations"
}
