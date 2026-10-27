package blog

import (
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// LongText preserves large Unicode content using each supported database's
// native large-text type, without imposing MySQL-specific DDL on other drivers.
type LongText string

func (LongText) GormDataType() string { return "text" }

func (LongText) GormDBDataType(db *gorm.DB, _ *schema.Field) string {
	switch db.Dialector.Name() {
	case "mysql":
		return "longtext"
	case "sqlserver":
		return "nvarchar(max)"
	case "oracle":
		return "clob"
	default:
		return "text"
	}
}
