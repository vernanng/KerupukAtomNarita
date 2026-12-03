package db

import _ "embed"

//go:embed migrations/002_shop.sql
var Schema string

//go:embed migrations/003_orders.sql
var Orders string
