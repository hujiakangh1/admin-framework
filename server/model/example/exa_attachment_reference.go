package example

// ExaAttachmentReference binds a managed object to a saved business record.
// Business code writes these references in the same transaction as the record.
type ExaAttachmentReference struct {
	ID           uint   `gorm:"primaryKey"`
	FileID       uint   `gorm:"not null;uniqueIndex:idx_attachment_binding;index"`
	BusinessType string `gorm:"size:64;not null;uniqueIndex:idx_attachment_binding"`
	BusinessID   uint   `gorm:"not null;uniqueIndex:idx_attachment_binding"`
}

func (ExaAttachmentReference) TableName() string { return "exa_attachment_references" }
