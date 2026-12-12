//go:build !unix

package app

// freeBytes is unknown on this platform, so the free-space check is skipped
// rather than guessed.
func freeBytes(dir string) (uint64, error) { return 0, nil }
