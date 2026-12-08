package utils

import (
	"errors"

	"gorm.io/gorm"
)

// MissingSchema lists the tables and columns the given models need but the
// connected database lacks, as "table" or "table.column". It only reads the
// schema. Environments with disable-auto-migrate must migrate before deploying
// a version that adds model fields; this makes a skipped migration visible.
func MissingSchema(db *gorm.DB, models ...any) ([]string, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	// The migrator reports a lookup error as "absent"; check the connection
	// first so an unreachable database is not mistaken for a missing schema.
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if err := sqlDB.Ping(); err != nil {
		return nil, err
	}
	missing := make([]string, 0)
	migrator := db.Migrator()
	for _, value := range models {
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
