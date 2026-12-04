// Package migrations содержит SQL-скрипты схемы базы данных.
package migrations

import _ "embed"

// InitSQL — содержимое 001_init.sql.
//
//go:embed 001_init.sql
var InitSQL string
