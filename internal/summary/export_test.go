package summary

// SetCaseInsensitive switches path comparison for a test and returns a function that restores it.
func SetCaseInsensitive(b bool) func() {
	old := caseInsensitive
	caseInsensitive = b
	return func() { caseInsensitive = old }
}
