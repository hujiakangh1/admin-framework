package example

import (
	"errors"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"gorm.io/gorm"
)

var (
	// ErrAttachmentStorage marks failures while writing the object to the storage backend.
	ErrAttachmentStorage = errors.New("附件存储失败")
	// ErrAttachmentRegistry marks failures while recording the file in the database.
	ErrAttachmentRegistry = errors.New("附件登记失败")
)

// MissingManagedFileSchema lists the tables and columns the managed attachment
// models need but the connected database lacks, as "table" or "table.column".
// Environments with disable-auto-migrate must migrate before deploying a
// version that adds model fields; this makes a skipped migration visible.
func MissingManagedFileSchema(db *gorm.DB) ([]string, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	missing := make([]string, 0)
	migrator := db.Migrator()
	for _, value := range []any{&model.ExaFileUploadAndDownload{}, &model.ExaAttachmentReference{}} {
		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(value); err != nil {
			return nil, err
		}
		table := statement.Schema.Table
		if !migrator.HasTable(table) {
			missing = append(missing, table)
			continue
		}
		for _, field := range statement.Schema.Fields {
			if field.DBName == "" {
				continue
			}
			if !migrator.HasColumn(value, field.DBName) {
				missing = append(missing, table+"."+field.DBName)
			}
		}
	}
	return missing, nil
}
