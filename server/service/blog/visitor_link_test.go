package blog_test

import (
	"regexp"
	"strings"
	"testing"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestVisitorLinkValidation(t *testing.T) {
	db := newBlogTestDB(t)
	links := blogService.NewVisitorLinkService(db)
	for _, name := range []string{"", "   ", strings.Repeat("长", 51), "甲\n乙", "甲\t乙"} {
		_, err := links.Save(blogReq.SaveVisitorLinkReq{Name: name})
		require.True(t, blogService.IsValidationError(err), "%q: %v", name, err)
	}

	link, err := links.Save(blogReq.SaveVisitorLinkReq{Name: "  " + strings.Repeat("长", 50) + " "})
	require.NoError(t, err)
	require.Equal(t, strings.Repeat("长", 50), link.Name)
	require.Regexp(t, regexp.MustCompile(`^[abcdefghjkmnpqrstuvwxyz23456789]{8}$`), link.Code)
	require.Zero(t, link.Visits)
	require.Nil(t, link.LastVisitAt)

	renamed, err := links.Save(blogReq.SaveVisitorLinkReq{ID: link.ID, Name: "乙公司-简历"})
	require.NoError(t, err)
	require.Equal(t, link.ID, renamed.ID)
	require.Equal(t, link.Code, renamed.Code)
	require.Equal(t, "乙公司-简历", renamed.Name)

	_, err = links.Save(blogReq.SaveVisitorLinkReq{ID: 999, Name: "不存在"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestVisitorLinkLimit(t *testing.T) {
	db := newBlogTestDB(t)
	links := blogService.NewVisitorLinkService(db)
	first, err := links.Save(blogReq.SaveVisitorLinkReq{Name: "第一个"})
	require.NoError(t, err)
	rows := make([]blog.VisitorLink, 199)
	for i := range rows {
		rows[i] = blog.VisitorLink{Name: "x", Code: strings.Repeat("z", 5) + string(rune('a'+i/26)) + string(rune('a'+i%26))}
	}
	require.NoError(t, db.Create(&rows).Error)

	_, err = links.Save(blogReq.SaveVisitorLinkReq{Name: "第 201 个"})
	require.EqualError(t, err, "专属链接最多 200 个，请先删除不用的")
	_, err = links.Save(blogReq.SaveVisitorLinkReq{ID: first.ID, Name: "改名仍可以"})
	require.NoError(t, err)
	require.NoError(t, links.Delete(first.ID))
	_, err = links.Save(blogReq.SaveVisitorLinkReq{Name: "删除后可以"})
	require.NoError(t, err)
}
