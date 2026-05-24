// Embed-обёртка над goose .sql для бинаря cmd/migrate.
// Миграции попадают внутрь образа, отдельный volume не нужен.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
