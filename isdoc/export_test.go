package isdoc

// SetMaxUnpacked sets the bound of the size of the files that ParseArchive
// decompresses, and returns the previous one.
func SetMaxUnpacked(n int64) int64 {
	old := maxUnpacked
	maxUnpacked = n
	return old
}
