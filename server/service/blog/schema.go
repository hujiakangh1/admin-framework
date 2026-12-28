package blog

import (
	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"gorm.io/gorm"
)

// MissingBlogSchema lists the blog tables and columns the current models need
// but the connected database lacks, as "table" or "table.column".
func MissingBlogSchema(db *gorm.DB) ([]string, error) {
	return utils.MissingSchema(db,
		&blog.Article{},
		&blog.CaseStudy{},
		&blog.SiteProfile{},
		&blog.SlugReservation{},
		&blog.GitHubProject{},
		&blog.VisitorLink{},
		&blog.Visit{},
		&blog.VisitPage{},
	)
}
