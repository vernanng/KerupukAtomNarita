package db

import _ "embed"

//go:embed migrations/001_notes.sql
var Schema string
