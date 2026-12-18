//go:build unix

package backup

import (
	"os"
	"syscall"
	"testing"
)

// TestMain sets a fixed umask, because the tests create their source files
// with os.WriteFile and os.MkdirAll and compare the modes that come back
// from a restore. With a stricter umask, such as 0007, the 0755 fixtures
// would already be 0750 on disk.
func TestMain(m *testing.M) {
	syscall.Umask(0o022)
	os.Exit(m.Run())
}
