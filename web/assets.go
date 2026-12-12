package webassets

import "embed"

// Files содержит HTML-шаблоны, стили и JavaScript интерфейса.

//go:embed templates/* static/css/* static/js/*
var Files embed.FS
