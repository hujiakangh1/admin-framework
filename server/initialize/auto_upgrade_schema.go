package initialize

import (
	"fmt"
	"reflect"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// schemaChanges records what an additive upgrade created. Columns and indexes
// are written as table.name.
type schemaChanges struct {
	CreatedTables []string
	AddedColumns  []string
	AddedIndexes  []string
}

func (c schemaChanges) empty() bool {
	return len(c.CreatedTables) == 0 && len(c.AddedColumns) == 0 && len(c.AddedIndexes) == 0
}

// upgradeSchema brings the database up to the models by adding only: missing
// tables (including many-to-many join tables), missing columns and missing
// indexes. It never alters, drops or renames anything, so an existing column
// that differs from its model is left exactly as it is.
func upgradeSchema(db *gorm.DB, models []interface{}) (schemaChanges, error) {
	var changes schemaChanges
	migrator := db.Migrator()
	for _, model := range models {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return changes, fmt.Errorf("自动升级解析模型 %T 失败: %w", model, err)
		}
		table := stmt.Schema.Table
		if !migrator.HasTable(model) {
			if err := migrator.CreateTable(model); err != nil {
				return changes, fmt.Errorf("自动升级新建表 %s 失败: %w", table, err)
			}
			changes.CreatedTables = append(changes.CreatedTables, table)
		} else if err := addMissingColumnsAndIndexes(db, model, stmt.Schema, &changes); err != nil {
			return changes, err
		}
		if err := createMissingJoinTables(db, stmt.Schema, &changes); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

func addMissingColumnsAndIndexes(db *gorm.DB, model interface{}, s *schema.Schema, changes *schemaChanges) error {
	migrator := db.Migrator()
	var missing []string
	for _, name := range s.DBNames {
		field := s.FieldsByDBName[name]
		if field == nil || field.IgnoreMigration || migrator.HasColumn(model, name) {
			continue
		}
		// The previous release does not know this column; after a rollback its
		// INSERTs would fail on a NOT NULL column with no default.
		if field.NotNull && !field.HasDefaultValue && !field.PrimaryKey {
			return fmt.Errorf("自动升级 %s.%s 是没有默认值的 NOT NULL 字段，不能补到已有表：回滚后旧版本写入会失败，请给字段加默认值或允许为空", s.Table, name)
		}
		missing = append(missing, name)
	}
	for _, name := range missing {
		if err := migrator.AddColumn(model, name); err != nil {
			return fmt.Errorf("自动升级 %s.%s 补字段失败: %w", s.Table, name, err)
		}
		changes.AddedColumns = append(changes.AddedColumns, s.Table+"."+name)
	}
	for _, index := range s.ParseIndexes() {
		if migrator.HasIndex(model, index.Name) {
			continue
		}
		if err := migrator.CreateIndex(model, index.Name); err != nil {
			return fmt.Errorf("自动升级 %s.%s 补索引失败: %w", s.Table, index.Name, err)
		}
		changes.AddedIndexes = append(changes.AddedIndexes, s.Table+"."+index.Name)
	}
	return nil
}

// createMissingJoinTables mirrors how GORM's AutoMigrate builds join tables,
// but only creates the ones that do not exist yet.
func createMissingJoinTables(db *gorm.DB, s *schema.Schema, changes *schemaChanges) error {
	for _, rel := range s.Relationships.Relations {
		if rel.JoinTable == nil || rel.Field.IgnoreMigration {
			continue
		}
		joinTable := rel.JoinTable.Table
		tx := db.Table(joinTable)
		joinValue := reflect.New(rel.JoinTable.ModelType).Interface()
		if tx.Migrator().HasTable(joinTable) {
			continue
		}
		if err := tx.Migrator().CreateTable(joinValue); err != nil {
			return fmt.Errorf("自动升级新建关联表 %s 失败: %w", joinTable, err)
		}
		changes.CreatedTables = append(changes.CreatedTables, joinTable)
	}
	return nil
}
