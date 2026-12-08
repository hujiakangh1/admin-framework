package example

import (
	"errors"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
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
	return utils.MissingSchema(db, &model.ExaFileUploadAndDownload{}, &model.ExaAttachmentReference{})
}
