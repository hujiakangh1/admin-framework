package initialize

import (
	"testing"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newUpgradeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

type probeV1 struct {
	ID   uint
	Name string
	Code string
}

func (probeV1) TableName() string { return "upgrade_probes" }

type probeV2 struct {
	ID   uint
	Name string
	Code string `gorm:"size:32;index"`
	Note string `gorm:"size:64"`
}

func (probeV2) TableName() string { return "upgrade_probes" }

type probeUnique struct {
	ID   uint
	Name string
	Code string `gorm:"uniqueIndex:idx_probe_code_unique"`
}

func (probeUnique) TableName() string { return "upgrade_probes" }

type probeWide struct {
	ID   uint
	Name string `gorm:"size:200"`
}

func (probeWide) TableName() string { return "upgrade_probes" }

type probeTag struct {
	ID   uint
	Name string
}

func (probeTag) TableName() string { return "probe_tags" }

type probeOwner struct {
	ID   uint
	Tags []probeTag `gorm:"many2many:probe_links"`
}

func (probeOwner) TableName() string { return "probe_owners" }

func TestUpgradeSchemaCreatesMissingTables(t *testing.T) {
	db := newUpgradeTestDB(t)

	changes, err := upgradeSchema(db, managedModels())
	require.NoError(t, err)
	require.Contains(t, changes.CreatedTables, "kdlx_schedules")
	for _, table := range []string{"hub_flows", "hub_tasks", "hub_task_logs", "hub_doc_links", "hub_api_usage", "hub_source_items"} {
		require.Contains(t, changes.CreatedTables, table)
	}
	require.Contains(t, changes.CreatedTables, "sys_authority_menus")
	require.Contains(t, changes.CreatedTables, "casbin_rule")
	for _, model := range managedModels() {
		require.True(t, db.Migrator().HasTable(model), "%T", model)
	}

	again, err := upgradeSchema(db, managedModels())
	require.NoError(t, err)
	require.Empty(t, again.CreatedTables)
	require.Empty(t, again.AddedColumns)
	require.Empty(t, again.AddedIndexes)
}

func TestUpgradeSchemaAddsMissingColumnAndIndex(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.Migrator().CreateTable(&probeV1{}))
	require.NoError(t, db.Create(&probeV1{Name: "keep", Code: "A"}).Error)

	changes, err := upgradeSchema(db, []interface{}{&probeV2{}})
	require.NoError(t, err)
	require.Empty(t, changes.CreatedTables)
	require.Equal(t, []string{"upgrade_probes.note"}, changes.AddedColumns)
	require.Equal(t, []string{"upgrade_probes.idx_upgrade_probes_code"}, changes.AddedIndexes)
	require.True(t, db.Migrator().HasIndex(&probeV2{}, "idx_upgrade_probes_code"))

	var row probeV2
	require.NoError(t, db.First(&row).Error)
	require.Equal(t, "keep", row.Name)
	require.Equal(t, "A", row.Code)
}

func TestUpgradeSchemaLeavesExistingColumnsAlone(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.Exec("CREATE TABLE upgrade_probes (id integer primary key, name varchar(10))").Error)

	changes, err := upgradeSchema(db, []interface{}{&probeWide{}})
	require.NoError(t, err)
	require.Empty(t, changes.CreatedTables)
	require.Empty(t, changes.AddedColumns)
	require.Empty(t, changes.AddedIndexes)

	var ddl string
	require.NoError(t, db.Raw("SELECT sql FROM sqlite_master WHERE name = 'upgrade_probes'").Scan(&ddl).Error)
	require.Contains(t, ddl, "varchar(10)")
}

func TestUpgradeSchemaCreatesMissingJoinTable(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.Migrator().CreateTable(&probeOwner{}, &probeTag{}))
	require.False(t, db.Migrator().HasTable("probe_links"))

	changes, err := upgradeSchema(db, []interface{}{&probeOwner{}, &probeTag{}})
	require.NoError(t, err)
	require.Equal(t, []string{"probe_links"}, changes.CreatedTables)
	require.True(t, db.Migrator().HasTable("probe_links"))

	again, err := upgradeSchema(db, []interface{}{&probeOwner{}, &probeTag{}})
	require.NoError(t, err)
	require.Empty(t, again.CreatedTables)
}

func TestUpgradeSchemaReportsIndexFailureWithTable(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.Migrator().CreateTable(&probeV1{}))
	require.NoError(t, db.Create(&[]probeV1{{Name: "a", Code: "dup"}, {Name: "b", Code: "dup"}}).Error)

	_, err := upgradeSchema(db, []interface{}{&probeUnique{}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "upgrade_probes")
	require.Contains(t, err.Error(), "idx_probe_code_unique")
}

type probeNotNull struct {
	ID   uint
	Name string
	Code string
	Must string `gorm:"size:32;not null"`
}

func (probeNotNull) TableName() string { return "upgrade_probes" }

type probeNotNullDefault struct {
	ID   uint
	Name string
	Code string
	Must string `gorm:"size:32;not null;default:''"`
}

func (probeNotNullDefault) TableName() string { return "upgrade_probes" }

// A NOT NULL column without a default would break INSERTs from the previous
// release after a rollback, so it is refused before any DDL runs.
func TestUpgradeSchemaRefusesNotNullColumnWithoutDefault(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.AutoMigrate(&probeV1{}))
	_, err := upgradeSchema(db, []interface{}{probeNotNull{}})
	require.ErrorContains(t, err, "upgrade_probes.must")
	require.ErrorContains(t, err, "默认值")
	require.False(t, db.Migrator().HasColumn("upgrade_probes", "must"))

	changes, err := upgradeSchema(db, []interface{}{probeNotNullDefault{}})
	require.NoError(t, err)
	require.Equal(t, []string{"upgrade_probes.must"}, changes.AddedColumns)
}

// Sites that already run the GitHub-only release have blog_github_projects
// without the platform column; the startup upgrade must add it and existing
// rows must read as GitHub.
func TestUpgradeAddsGitHubProjectPlatformColumn(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.AutoMigrate(&blog.GitHubProject{}))
	require.NoError(t, db.Migrator().DropColumn(&blog.GitHubProject{}, "platform"))
	require.False(t, db.Migrator().HasColumn(&blog.GitHubProject{}, "platform"))
	require.NoError(t, db.Exec(`INSERT INTO blog_github_projects (owner, repo, full_name_key, sync_status) VALUES ('Old', 'Repo', 'old/repo', 'ok')`).Error)

	changes, err := upgradeSchema(db, []interface{}{&blog.GitHubProject{}})
	require.NoError(t, err)
	require.Contains(t, changes.AddedColumns, "blog_github_projects.platform")
	var platform string
	require.NoError(t, db.Raw(`SELECT platform FROM blog_github_projects WHERE full_name_key = 'old/repo'`).Scan(&platform).Error)
	require.Equal(t, "github", platform)
}

func TestUpgradeAddsCaseStudyMyRoleColumn(t *testing.T) {
	db := newUpgradeTestDB(t)
	require.NoError(t, db.AutoMigrate(&blog.CaseStudy{}))
	require.NoError(t, db.Migrator().DropColumn(&blog.CaseStudy{}, "my_role"))
	require.NoError(t, db.Exec(`INSERT INTO blog_case_studies (title, slug, scenario, result_summary, pain_points, solution, result_metrics) VALUES ('旧案例', 'old-case', '', '', '', '', '')`).Error)

	changes, err := upgradeSchema(db, []interface{}{&blog.CaseStudy{}})
	require.NoError(t, err)
	require.Contains(t, changes.AddedColumns, "blog_case_studies.my_role")
	var role *string
	require.NoError(t, db.Raw(`SELECT my_role FROM blog_case_studies WHERE slug = 'old-case'`).Scan(&role).Error)
	require.NotNil(t, role)
	require.Empty(t, *role)
}
