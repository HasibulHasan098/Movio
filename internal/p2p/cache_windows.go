//go:build windows

package p2p

import (
	"os"
	"syscall"
	"unsafe"
)

// releaseRange deallocates [off, off+n) of a file so the disk space is actually freed (NTFS sparse files).
func releaseRange(path string, off, n int64) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer f.Close()
	h := syscall.Handle(f.Fd())
	var ret uint32
	const fsctlSetSparse, fsctlSetZeroData = 0x900C4, 0x980C8
	syscall.DeviceIoControl(h, fsctlSetSparse, nil, 0, nil, 0, &ret, nil)
	zero := struct{ From, To int64 }{off, off + n}
	syscall.DeviceIoControl(h, fsctlSetZeroData, (*byte)(unsafe.Pointer(&zero)), 16, nil, 0, &ret, nil)
}

var pGetCompressedFileSize = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// allocatedSize returns the on-disk size (sparse holes excluded).
func allocatedSize(path string, fallback int64) int64 {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return fallback
	}
	var hi uint32
	lo, _, _ := pGetCompressedFileSize.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&hi)))
	if lo == 0xFFFFFFFF {
		return fallback
	}
	return int64(hi)<<32 | int64(uint32(lo))
}
