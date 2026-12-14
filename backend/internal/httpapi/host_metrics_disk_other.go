//go:build !linux

package httpapi

// rootFilesystemUsage is only implemented on Linux, where /proc and syscall.Statfs are
// available; other platforms report no disk usage instead of failing to build.
func rootFilesystemUsage() (uint64, uint64) { return 0, 0 }
