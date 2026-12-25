package shop

const (
	titles  = "SELECT title FROM goods"
	totals  = "SELECT total FROM invoices"
	setting = "SELECT value FROM settings WHERE name = $1"
)
