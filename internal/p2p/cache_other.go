//go:build !windows

package p2p

// releaseRange: no sparse-file call off Windows; the rolling cache simply deletes old pieces.
func releaseRange(path string, off, n int64) {}

func allocatedSize(path string, fallback int64) int64 { return fallback }
