//go:build windows

package linkfs

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
)

const (
	ioReparseTagMountPoint = 0xA0000003
	fsctlSetReparsePoint   = 0x000900A4
)

// LinkDir creates a directory junction at linkPath that points at target.
func LinkDir(target, linkPath string) (err error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if err := os.Mkdir(linkPath, 0o777); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(linkPath)
		}
	}()

	name, err := syscall.UTF16PtrFromString(linkPath)
	if err != nil {
		return err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)

	substitute, err := syscall.UTF16FromString(`\??\` + abs)
	if err != nil {
		return err
	}
	print, err := syscall.UTF16FromString(abs)
	if err != nil {
		return err
	}
	subLen := 2 * (len(substitute) - 1)
	printLen := 2 * (len(print) - 1)

	// REPARSE_DATA_BUFFER (8 bytes) + MOUNT_POINT_REPARSE_BUFFER (8 bytes) +
	// substitute name, NUL, print name, NUL.
	buf := make([]byte, 16+subLen+2+printLen+2)
	binary.LittleEndian.PutUint32(buf[0:], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(buf)-8))
	binary.LittleEndian.PutUint16(buf[8:], 0)
	binary.LittleEndian.PutUint16(buf[10:], uint16(subLen))
	binary.LittleEndian.PutUint16(buf[12:], uint16(subLen+2))
	binary.LittleEndian.PutUint16(buf[14:], uint16(printLen))

	offset := 16
	for _, unit := range substitute[:len(substitute)-1] {
		binary.LittleEndian.PutUint16(buf[offset:], unit)
		offset += 2
	}
	offset += 2
	for _, unit := range print[:len(print)-1] {
		binary.LittleEndian.PutUint16(buf[offset:], unit)
		offset += 2
	}

	var returned uint32
	return syscall.DeviceIoControl(handle, fsctlSetReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &returned, nil)
}

func isReparse(info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// junctionTarget is unused on Windows: os.Readlink reads junctions too.
func junctionTarget(string) (string, bool) {
	return "", false
}
