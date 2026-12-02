package db

import _ "embed"

//go:embed migrations/002_shop.sql
var Schema string
