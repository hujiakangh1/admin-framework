package blog_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/stretchr/testify/require"
)

func TestBlogCreateRejectsClientSuppliedID(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	article := blogModel.Article{Title: "Original", Slug: "original-article", Summary: "summary", ContentMarkdown: "body", Status: blogModel.PublicationStatusDraft}
	caseStudy := blogModel.CaseStudy{Title: "Original", Slug: "original-case", Scenario: "scenario", ResultSummary: "result", PainPoints: "pain", Solution: "solution", ResultMetrics: "metrics", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusDraft}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, db.Create(&caseStudy).Error)

	for _, testCase := range []struct {
		name string
		path string
		body string
	}{
		{
			name: "article", path: "/blog/articles",
			body: `{"id":` + jsonNumber(article.ID) + `,"title":"Changed","slug":"changed-article","summary":"summary","contentMarkdown":"body"}`,
		},
		{
			name: "case", path: "/blog/cases",
			body: `{"id":` + jsonNumber(caseStudy.ID) + `,"title":"Changed","slug":"changed-case","scenario":"scenario","resultSummary":"result","painPoints":"pain","solution":"solution","resultMetrics":"metrics","technologyStack":[]}`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := blogJSONRequest(t, engine, http.MethodPost, testCase.path, []byte(testCase.body))
			require.Equal(t, 7, responseCode(t, body))
		})
	}

	var storedArticle blogModel.Article
	require.NoError(t, db.First(&storedArticle, article.ID).Error)
	require.Equal(t, "Original", storedArticle.Title)
	var storedCase blogModel.CaseStudy
	require.NoError(t, db.First(&storedCase, caseStudy.ID).Error)
	require.Equal(t, "Original", storedCase.Title)
}

func TestBlogUpdateRejectsZeroPathID(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	for _, testCase := range []struct {
		name string
		path string
		body string
	}{
		{
			name: "article", path: "/blog/articles/0",
			body: `{"title":"New","slug":"new-article","summary":"summary","contentMarkdown":"body"}`,
		},
		{
			name: "case", path: "/blog/cases/0",
			body: `{"title":"New","slug":"new-case","scenario":"scenario","resultSummary":"result","painPoints":"pain","solution":"solution","resultMetrics":"metrics","technologyStack":[]}`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := blogJSONRequest(t, engine, http.MethodPut, testCase.path, []byte(testCase.body))
			require.Equal(t, 7, responseCode(t, body))
		})
	}
	var articleCount, caseCount int64
	require.NoError(t, db.Model(&blogModel.Article{}).Count(&articleCount).Error)
	require.NoError(t, db.Model(&blogModel.CaseStudy{}).Count(&caseCount).Error)
	require.Zero(t, articleCount)
	require.Zero(t, caseCount)
}

func TestBlogPublishAcceptsEmptyRequestBody(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	article := blogModel.Article{Title: "Article", Slug: "publish-article", Summary: "summary", ContentMarkdown: "body", Status: blogModel.PublicationStatusDraft}
	caseStudy := blogModel.CaseStudy{Title: "Case", Slug: "publish-case", Scenario: "scenario", ResultSummary: "result", PainPoints: "pain", Solution: "solution", ResultMetrics: "metrics", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusDraft}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, db.Create(&caseStudy).Error)

	for _, testCase := range []struct {
		name string
		path string
	}{
		{name: "article", path: "/blog/articles/" + jsonNumber(article.ID) + "/publish"},
		{name: "case", path: "/blog/cases/" + jsonNumber(caseStudy.ID) + "/publish"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := blogJSONRequest(t, engine, http.MethodPost, testCase.path, nil)
			require.Equal(t, 0, responseCode(t, body))
		})
	}

	var storedArticle blogModel.Article
	require.NoError(t, db.First(&storedArticle, article.ID).Error)
	require.Equal(t, blogModel.PublicationStatusPublished, storedArticle.Status)
	require.NotNil(t, storedArticle.PublishedAt)
	require.WithinDuration(t, time.Now(), *storedArticle.PublishedAt, time.Minute)
	var storedCase blogModel.CaseStudy
	require.NoError(t, db.First(&storedCase, caseStudy.ID).Error)
	require.Equal(t, blogModel.PublicationStatusPublished, storedCase.Status)
	require.NotNil(t, storedCase.PublishedAt)
}

func TestBlogPublishRejectsMalformedRequestBody(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	article := blogModel.Article{Title: "Article", Slug: "malformed-article", Summary: "summary", ContentMarkdown: "body", Status: blogModel.PublicationStatusDraft}
	caseStudy := blogModel.CaseStudy{Title: "Case", Slug: "malformed-case", Scenario: "scenario", ResultSummary: "result", PainPoints: "pain", Solution: "solution", ResultMetrics: "metrics", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusDraft}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, db.Create(&caseStudy).Error)

	for _, testCase := range []struct {
		name string
		path string
	}{
		{name: "article", path: "/blog/articles/" + jsonNumber(article.ID) + "/publish"},
		{name: "case", path: "/blog/cases/" + jsonNumber(caseStudy.ID) + "/publish"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := blogJSONRequest(t, engine, http.MethodPost, testCase.path, []byte(`{"publishedAt":`))
			require.Equal(t, 7, responseCode(t, body))
		})
	}

	var storedArticle blogModel.Article
	require.NoError(t, db.First(&storedArticle, article.ID).Error)
	require.Equal(t, blogModel.PublicationStatusDraft, storedArticle.Status)
	var storedCase blogModel.CaseStudy
	require.NoError(t, db.First(&storedCase, caseStudy.ID).Error)
	require.Equal(t, blogModel.PublicationStatusDraft, storedCase.Status)
}

func blogJSONRequest(t *testing.T, engine http.Handler, method, path string, body []byte) map[string]json.RawMessage {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)
	var envelope map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(writer.Body.Bytes(), &envelope))
	return envelope
}

func responseCode(t *testing.T, envelope map[string]json.RawMessage) int {
	t.Helper()
	var code int
	require.NoError(t, json.Unmarshal(envelope["code"], &code))
	return code
}

func jsonNumber(value uint) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
