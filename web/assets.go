package webassets

import "embed"

// Files содержит HTML-шаблоны, стили и JavaScript интерфейса.
// Встраивание целых каталогов рекурсивно: новые вложенные каталоги
// (например, static/img) попадают в бинарник автоматически.
//
//go:embed templates static
var Files embed.FS
