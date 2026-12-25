package size

// Show uses what the system says, which may be nothing on one of them.
func Show() int {
	width, _ := width()
	return width
}
