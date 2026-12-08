package blog_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
)

// Bind JSON at the service boundary so these tests exercise the deployed save contract.
func certificationRequest(t *testing.T, fields map[string]any) blogReq.SaveSiteProfileReq {
	t.Helper()
	data, err := json.Marshal(fields)
	require.NoError(t, err)
	var req blogReq.SaveSiteProfileReq
	require.NoError(t, json.Unmarshal(data, &req))
	return req
}

func certificationFixture() map[string]any {
	return map[string]any{
		"name": " 示例财务认证 ", "issuer": " 示例机构 ", "issuedOn": "2026-01-01",
		"expiresOn": "2027-01-01", "imageUrl": "", "verificationUrl": "https://example.test/certificate",
		"sortOrder": 0, "isPublic": true, "featured": true,
	}
}

func jsonObject(t *testing.T, value any) map[string]any {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	var object map[string]any
	require.NoError(t, json.Unmarshal(data, &object))
	return object
}

func TestCertificationRoundtripAndPublicPrivacy(t *testing.T) {
	db := newBlogTestDB(t)
	service := svc.NewSiteProfileService(db)
	first, private, early := certificationFixture(), certificationFixture(), certificationFixture()
	private["name"], private["isPublic"] = "Private certification", false
	private["verificationUrl"] = "https://private.example.test/secret-certificate"
	early["name"], early["sortOrder"] = "First certification", -1
	admin, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{first, private, early}}))
	require.NoError(t, err)
	require.Len(t, jsonObject(t, admin)["certifications"], 3)
	reloaded, err := service.GetAdmin()
	require.NoError(t, err)
	require.Equal(t, jsonObject(t, admin)["certifications"], jsonObject(t, reloaded)["certifications"])
	public, err := service.GetPublic()
	require.NoError(t, err)
	certs := jsonObject(t, public)["certifications"].([]any)
	require.Len(t, certs, 2)
	require.Equal(t, "First certification", certs[0].(map[string]any)["name"])
	require.Equal(t, "示例财务认证", certs[1].(map[string]any)["name"])
	require.Equal(t, "示例机构", certs[1].(map[string]any)["issuer"])
	require.NotContains(t, certs[0].(map[string]any), "isPublic")
	raw, err := json.Marshal(public)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "Private certification")
	require.NotContains(t, string(raw), "secret-certificate")
}

func TestCertificationNumberIsTrimmedAndPublishedOnlyForPublicItems(t *testing.T) {
	service := svc.NewSiteProfileService(newBlogTestDB(t))
	shown, hidden := certificationFixture(), certificationFixture()
	shown["certificateNumber"] = " CERT-2026-000001 "
	hidden["name"], hidden["isPublic"], hidden["certificateNumber"] = "Private certification", false, "PRIVATE-NO-0001"
	admin, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{shown, hidden}}))
	require.NoError(t, err)
	adminCerts := jsonObject(t, admin)["certifications"].([]any)
	require.Equal(t, "CERT-2026-000001", adminCerts[0].(map[string]any)["certificateNumber"])
	require.Equal(t, "PRIVATE-NO-0001", adminCerts[1].(map[string]any)["certificateNumber"])
	public, err := service.GetPublic()
	require.NoError(t, err)
	certs := jsonObject(t, public)["certifications"].([]any)
	require.Len(t, certs, 1)
	require.Equal(t, "CERT-2026-000001", certs[0].(map[string]any)["certificateNumber"])
	raw, err := json.Marshal(public)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "PRIVATE-NO-0001")
}

func TestCertificationOmittedOrNullPreservesButEmptyClears(t *testing.T) {
	service := svc.NewSiteProfileService(newBlogTestDB(t))
	_, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{certificationFixture()}}))
	require.NoError(t, err)
	for _, fields := range []map[string]any{{"brandName": "legacy client"}, {"certifications": nil}} {
		admin, saveErr := service.Save(certificationRequest(t, fields))
		require.NoError(t, saveErr)
		require.Len(t, jsonObject(t, admin)["certifications"], 1)
	}
	admin, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{}}))
	require.NoError(t, err)
	require.Equal(t, []any{}, jsonObject(t, admin)["certifications"])
	public, err := service.GetPublic()
	require.NoError(t, err)
	require.Equal(t, []any{}, jsonObject(t, public)["certifications"])
}

func TestCertificationValidationDoesNotOverwriteStoredData(t *testing.T) {
	for index, test := range []struct {
		field string
		value any
	}{
		{"name", " "}, {"issuer", ""}, {"name", strings.Repeat("证", 201)},
		{"issuer", strings.Repeat("x", 201)}, {"issuedOn", "2026-02-30"}, {"issuedOn", "2026-1-01"},
		{"expiresOn", "2025-12-31"}, {"verificationUrl", ""},
		{"verificationUrl", "http://example.test"}, {"verificationUrl", "javascript:alert(1)"},
		{"verificationUrl", "https://user:pass@example.test"}, {"verificationUrl", "https://:443/path"},
		{"verificationUrl", "https://example.test/" + strings.Repeat("a", 1024)},
		{"verificationUrl", "https://example.test:99999/cert"},
		{"verificationUrl", "https://example.test:65536/cert"},
		{"sortOrder", 100001}, {"sortOrder", -100001},
		{"certificateNumber", strings.Repeat("号", 101)}, {"certificateNumber", "CERT-2026\n-000001"},
	} {
		t.Run(fmt.Sprintf("%s/%d", test.field, index), func(t *testing.T) {
			service := svc.NewSiteProfileService(newBlogTestDB(t))
			_, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{certificationFixture()}}))
			require.NoError(t, err)
			bad := certificationFixture()
			bad[test.field] = test.value
			_, err = service.Save(certificationRequest(t, map[string]any{"brandName": "bad save", "certifications": []any{bad}}))
			require.Error(t, err)
			require.True(t, svc.IsValidationError(err), "must be a client validation error: %v", err)
			admin, err := service.GetAdmin()
			require.NoError(t, err)
			require.Len(t, jsonObject(t, admin)["certifications"], 1)
			require.NotEqual(t, "bad save", admin.BrandName)
		})
	}
}

func TestCertificationAcceptsValidHTTPSPortBoundaries(t *testing.T) {
	service := svc.NewSiteProfileService(newBlogTestDB(t))
	for _, port := range []string{"0", "65535"} {
		item := certificationFixture()
		item["verificationUrl"] = "https://example.test:" + port + "/cert"
		_, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{item}}))
		require.NoError(t, err)
	}
}

func TestCertificationPrivateIncompleteAndCountLimits(t *testing.T) {
	service := svc.NewSiteProfileService(newBlogTestDB(t))
	admin, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{map[string]any{}}}))
	require.NoError(t, err)
	require.Len(t, jsonObject(t, admin)["certifications"], 1)
	tooMany := make([]any, 51)
	for i := range tooMany {
		tooMany[i] = map[string]any{}
	}
	_, err = service.Save(certificationRequest(t, map[string]any{"certifications": tooMany}))
	require.Error(t, err)
	require.True(t, svc.IsValidationError(err))
	private := certificationFixture()
	private["isPublic"], private["issuedOn"] = false, "invalid"
	_, err = service.Save(certificationRequest(t, map[string]any{"certifications": []any{private}}))
	require.Error(t, err)
}

func TestCertificationAcceptsOnlyTrustedImages(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	media := example.ExaFileUploadAndDownload{Name: "certificate.png", Url: "uploads/certificate.png", IsServerUploaded: true}
	require.NoError(t, db.Create(&media).Error)
	service := svc.NewSiteProfileService(db)
	item := certificationFixture()
	item["imageUrl"], item["verificationUrl"] = media.Url, ""
	_, err := service.Save(certificationRequest(t, map[string]any{"certifications": []any{item}}))
	require.NoError(t, err)
	for _, raw := range []string{"https://external.example.test/cert.png", "data:image/png;base64,abc", "uploads/cert.svg"} {
		item["imageUrl"] = raw
		_, err = service.Save(certificationRequest(t, map[string]any{"certifications": []any{item}}))
		require.Error(t, err)
	}
	require.NoError(t, db.Delete(&media).Error)
	item["imageUrl"] = media.Url
	_, err = service.Save(certificationRequest(t, map[string]any{"certifications": []any{item}}))
	require.Error(t, err)
}

func TestCertificationMissingAndCorruptData(t *testing.T) {
	db := newBlogTestDB(t)
	service := svc.NewSiteProfileService(db)
	admin, err := service.GetAdmin()
	require.NoError(t, err)
	require.Equal(t, []any{}, jsonObject(t, admin)["certifications"])
	require.NoError(t, db.Model(&blog.SiteProfile{}).Where("id = ?", 1).Update("certifications_json", "broken").Error)
	_, err = service.GetPublic()
	require.Error(t, err)
}
