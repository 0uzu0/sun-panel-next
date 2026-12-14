//go:build linux

package httpapi

import "syscall"

// rootFilesystemUsage reports total and available bytes on the filesystem holding "/".
// Inside a container this is the container's own root filesystem, not the host's disks.
func rootFilesystemUsage() (uint64, uint64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0, 0
	}
	blockSize := uint64(stat.Bsize)
	return stat.Blocks * blockSize, stat.Bavail * blockSize
}
