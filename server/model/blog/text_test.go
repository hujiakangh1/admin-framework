package blog_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/dzwvip/gorm-oracle"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlserver"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestBlogJSONDefaultsUseMySQLExpressionSyntax(t *testing.T) {
	db := &gorm.DB{Config: &gorm.Config{Dialector: mysql.New(mysql.Config{SkipInitializeWithVersion: true})}}
	db.Statement = &gorm.Statement{DB: db}
	for _, entity := range []interface{}{&model.CaseStudy{}, &model.SiteProfile{}} {
		parsed, err := schema.Parse(entity, &sync.Map{}, schema.NamingStrategy{})
		require.NoError(t, err)
		for _, name := range []string{"TechnologyStackJSON", "CapabilitiesJSON", "ContactChannelsJSON", "CertificationsJSON"} {
			if field := parsed.LookUpField(name); field != nil {
				require.Equal(t, "longtext NOT NULL DEFAULT ('[]')", db.Migrator().FullDataTypeOf(field).SQL, parsed.Name+"."+name)
			}
		}
	}
}

func TestBlogJSONExpressionDefaultsPersistEmptyArrays(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.SiteProfile{}, &model.CaseStudy{}))
	profile := model.SiteProfile{}
	caseStudy := model.CaseStudy{Slug: "default-json"}
	require.NoError(t, db.Create(&profile).Error)
	require.NoError(t, db.Create(&caseStudy).Error)
	var savedProfile model.SiteProfile
	var savedCase model.CaseStudy
	require.NoError(t, db.First(&savedProfile, profile.ID).Error)
	require.NoError(t, db.First(&savedCase, caseStudy.ID).Error)
	for _, value := range []model.LongText{savedProfile.CapabilitiesJSON, savedProfile.ContactChannelsJSON, savedProfile.CertificationsJSON, savedCase.TechnologyStackJSON} {
		require.Equal(t, "[]", string(value))
	}
}

func TestBlogLongTextMigrationsUseDatabaseNativeTypes(t *testing.T) {
	cases := []struct {
		name    string
		dialect gorm.Dialector
		want    string
	}{
		{"mysql", mysql.New(mysql.Config{SkipInitializeWithVersion: true}), "longtext"},
		{"postgres", postgres.New(postgres.Config{}), "text"},
		{"sqlserver", sqlserver.New(sqlserver.Config{}), "nvarchar(max)"},
		{"oracle", oracle.Open(""), "clob"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &gorm.DB{Config: &gorm.Config{Dialector: tc.dialect}}
			db.Statement = &gorm.Statement{DB: db}
			for _, entity := range []interface{}{&model.Article{}, &model.CaseStudy{}, &model.SiteProfile{}} {
				parsed, err := schema.Parse(entity, &sync.Map{}, schema.NamingStrategy{})
				require.NoError(t, err)
				for _, name := range []string{"ContentMarkdown", "PainPoints", "Solution", "TechnicalImplementation", "ResultMetrics", "TechnologyStackJSON", "HeroSummary", "CapabilitiesJSON", "Biography", "ProfessionalFocus", "CollaborationApproach", "ContactChannelsJSON"} {
					if field := parsed.LookUpField(name); field != nil {
						got := strings.ToLower(db.Migrator().FullDataTypeOf(field).SQL)
						got = strings.TrimSuffix(strings.Split(got, " default ")[0], " not null")
						require.Equal(t, tc.want, got, parsed.Name+"."+name)
					}
				}
			}
		})
	}
}
