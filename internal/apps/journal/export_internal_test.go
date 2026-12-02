package journal

// SetArchivePhotoLimit lowers the import's total photo budget for a test and
// returns the function that puts it back.
func SetArchivePhotoLimit(n int64) (restore func()) {
	old := maxArchivePhotoBytes
	maxArchivePhotoBytes = n
	return func() { maxArchivePhotoBytes = old }
}
