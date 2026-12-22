package blog_test

import (
	"strings"
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
)

func saveCaseStudy(t *testing.T, service *blogService.CaseStudyService, slug string, sortOrder int, featured bool) blogRes.AdminCaseStudy {
	t.Helper()
	caseStudy, err := service.Save(blogReq.SaveCaseStudyReq{
		Title:                   slug,
		Slug:                    slug,
		Scenario:                "制造业",
		ResultSummary:           "效率提升",
		PainPoints:              "痛点",
		Solution:                "方案",
		TechnicalImplementation: "实现",
		ResultMetrics:           "指标",
		TechnologyStack:         []string{"Go", " Vue ", "Go"},
		SortOrder:               sortOrder,
		Featured:                featured,
	})
	require.NoError(t, err)
	return caseStudy
}

func TestCaseServicePublicListOrdersSortThenPublicationThenID(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	// Create the tied pair in reverse display order to prove id DESC is the
	// final deterministic tie breaker.
	second := saveCaseStudy(t, service, "second", 1, false)
	first := saveCaseStudy(t, service, "first", 1, false)
	third := saveCaseStudy(t, service, "third", 2, false)

	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(second.ID, &publishedAt))
	require.NoError(t, service.Publish(first.ID, &publishedAt))
	require.NoError(t, service.Publish(third.ID, &publishedAt))

	result, err := service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	cases := result.List.([]blogRes.PublicCaseSummary)
	require.Equal(t, []string{"first", "second", "third"}, []string{cases[0].Slug, cases[1].Slug, cases[2].Slug})
}

func TestCaseServiceRejectsSlugChangeAfterFirstPublication(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "published-case", 0, false)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))

	_, err := service.Save(blogReq.SaveCaseStudyReq{
		ID: caseStudy.ID, Title: "updated", Slug: "new-case-slug", Scenario: "场景", ResultSummary: "成果",
		PainPoints: "痛点", Solution: "方案", ResultMetrics: "指标",
	})
	require.EqualError(t, err, "已发布内容不能修改 slug")
}

func TestCaseServiceRejectsInvalidTechnologyStackAtSaveTime(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	for _, stack := range [][]string{
		{"Go", "   "},
		{
			"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
			"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty", "twenty-one",
		},
	} {
		_, err := service.Save(blogReq.SaveCaseStudyReq{
			Title: "case", Slug: "invalid-stack", TechnologyStack: stack,
		})
		require.EqualError(t, err, "技术栈必须是字符串数组")
	}
}

func TestCaseServicePublicListOnlyIncludesPublishedFeaturedCases(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	featured := saveCaseStudy(t, service, "featured-case", 0, true)
	normal := saveCaseStudy(t, service, "normal-case", 0, false)
	draft := saveCaseStudy(t, service, "draft-case", 0, true)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(featured.ID, &publishedAt))
	require.NoError(t, service.Publish(normal.ID, &publishedAt))

	featuredOnly := true
	result, err := service.ListPublic(blogReq.PublicListReq{Featured: &featuredOnly})
	require.NoError(t, err)
	cases := result.List.([]blogRes.PublicCaseSummary)
	require.Len(t, cases, 1)
	require.Equal(t, featured.Slug, cases[0].Slug)

	require.NoError(t, service.Offline(featured.ID))
	_, err = service.FindPublicBySlug(featured.Slug)
	require.ErrorIs(t, err, blogService.ErrPublicContentNotFound)

	result, err = service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	cases = result.List.([]blogRes.PublicCaseSummary)
	require.Len(t, cases, 1)
	require.Equal(t, normal.Slug, cases[0].Slug)
	require.NotEqual(t, draft.Slug, cases[0].Slug)
}

func TestCaseServicePublicDetailDecodesNonNilTechnologyStack(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "stack-case", 0, false)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))

	got, err := service.FindPublicBySlug(caseStudy.Slug)
	require.NoError(t, err)
	require.Equal(t, []string{"Go", "Vue"}, got.TechnologyStack)
	require.NotNil(t, got.TechnologyStack)
}

func TestCaseServiceLegacyCorruptTechnologyStackDoesNotReachPublicResponse(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "legacy-stack", 0, false)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))
	require.NoError(t, db.Model(&blog.CaseStudy{}).Where("id = ?", caseStudy.ID).Update("technology_stack_json", "not-json").Error)

	_, err := service.FindPublicBySlug(caseStudy.Slug)
	require.EqualError(t, err, "技术栈必须是字符串数组")
	_, err = service.FindAdminByID(caseStudy.ID)
	require.EqualError(t, err, "技术栈必须是字符串数组")
}

func TestCaseServiceRejectsSemanticallyInvalidPersistedTechnologyStacks(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "invalid-persisted-stack", 0, false)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))

	for _, encoded := range []string{
		`[null]`,
		`[ null ]`,
		`[""]`,
		`["   "]`,
		`["Go", "Go"]`,
		`[" Go "]`,
		`["one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty", "twenty-one"]`,
	} {
		t.Run(encoded, func(t *testing.T) {
			require.NoError(t, db.Model(&blog.CaseStudy{}).Where("id = ?", caseStudy.ID).Update("technology_stack_json", encoded).Error)
			_, err := service.FindPublicBySlug(caseStudy.Slug)
			require.EqualError(t, err, "技术栈必须是字符串数组")
			_, err = service.FindAdminByID(caseStudy.ID)
			require.EqualError(t, err, "技术栈必须是字符串数组")
		})
	}
}

func TestCaseServiceMapsValidEmptyPersistedTechnologyStackAsNonNil(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "empty-persisted-stack", 0, false)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))
	require.NoError(t, db.Model(&blog.CaseStudy{}).Where("id = ?", caseStudy.ID).Update("technology_stack_json", "[]").Error)

	public, err := service.FindPublicBySlug(caseStudy.Slug)
	require.NoError(t, err)
	require.NotNil(t, public.TechnologyStack)
	require.Empty(t, public.TechnologyStack)
	admin, err := service.FindAdminByID(caseStudy.ID)
	require.NoError(t, err)
	require.NotNil(t, admin.TechnologyStack)
	require.Empty(t, admin.TechnologyStack)
}

func TestCaseServiceSaveAfterEquivalentConcurrentPublishPreservesPublication(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "case-publication-lock", 0, false)

	staleEditorRequest := blogReq.SaveCaseStudyReq{
		ID: caseStudy.ID, Title: "edited", Slug: caseStudy.Slug, Scenario: "场景", ResultSummary: "成果",
		PainPoints: "痛点", Solution: "方案", ResultMetrics: "指标", TechnologyStack: []string{"Go"},
	}
	publishedAt := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(caseStudy.ID, &publishedAt))

	edited, err := service.Save(staleEditorRequest)
	require.NoError(t, err)
	require.Equal(t, blog.PublicationStatusPublished, edited.Status)
	require.Equal(t, publishedAt, *edited.PublishedAt)

	staleEditorRequest.Slug = "changed-after-publication"
	_, err = service.Save(staleEditorRequest)
	require.EqualError(t, err, "已发布内容不能修改 slug")
}

func TestCaseServiceUsesUpdateLocksForSaveAndPublish(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	caseStudy := saveCaseStudy(t, service, "case-update-lock", 0, false)

	requireUpdateLocks(t, db, "blog_case_studies", 2, func() {
		_, err := service.Save(blogReq.SaveCaseStudyReq{
			ID: caseStudy.ID, Title: "updated", Slug: caseStudy.Slug, Scenario: "场景", ResultSummary: "成果",
			PainPoints: "痛点", Solution: "方案", ResultMetrics: "指标", TechnologyStack: []string{"Go"},
		})
		require.NoError(t, err)
		require.NoError(t, service.Publish(caseStudy.ID, nil))
	})
}

func TestCaseServiceSavesAndExposesMyRole(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	const role = "方案设计、接口联调"
	saved, err := service.Save(blogReq.SaveCaseStudyReq{
		Title: "case", Slug: "role-case", Scenario: "场景", ResultSummary: "成果",
		PainPoints: "痛点", Solution: "方案", ResultMetrics: "指标", MyRole: "  " + role + "  ",
	})
	require.NoError(t, err)
	require.Equal(t, role, saved.MyRole)
	require.NoError(t, service.Publish(saved.ID, nil))

	result, err := service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	require.Equal(t, role, result.List.([]blogRes.PublicCaseSummary)[0].MyRole)
	public, err := service.FindPublicBySlug("role-case")
	require.NoError(t, err)
	require.Equal(t, role, public.MyRole)
	admin, err := service.FindAdminByID(saved.ID)
	require.NoError(t, err)
	require.Equal(t, role, admin.MyRole)
}

func TestCaseServiceLimitsMyRoleByCharacters(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	req := blogReq.SaveCaseStudyReq{Title: "case", Slug: "long-role", MyRole: strings.Repeat("角", 300)}
	saved, err := service.Save(req)
	require.NoError(t, err)
	require.Equal(t, req.MyRole, saved.MyRole)

	tooLong := req
	tooLong.ID = saved.ID
	tooLong.MyRole += "角"
	_, err = service.Save(tooLong)
	require.EqualError(t, err, "我的角色超出长度限制")
	stored, err := service.FindAdminByID(saved.ID)
	require.NoError(t, err)
	require.Equal(t, req.MyRole, stored.MyRole)
}

func TestCaseServiceMyRoleIsOptional(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewCaseStudyService(db)
	saved := saveCaseStudy(t, service, "no-role", 0, false)
	require.NoError(t, service.Publish(saved.ID, nil))
	_, err := service.Save(blogReq.SaveCaseStudyReq{
		ID: saved.ID, Title: "updated", Slug: "no-role", Scenario: "场景", ResultSummary: "成果",
		PainPoints: "痛点", Solution: "方案", ResultMetrics: "指标",
	})
	require.NoError(t, err)
	public, err := service.FindPublicBySlug("no-role")
	require.NoError(t, err)
	require.Equal(t, "updated", public.Title)
	require.Empty(t, public.MyRole)
}
