package zapret

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	windivertFlagSniff     = 0x0001
	windivertFlagRecvOnly  = 0x0004
	windivertFlagNoInstall = 0x0010
)

var (
	divertOnce    sync.Once
	divertLoadErr error
	wdOpen        *windows.LazyProc
	wdRecv        *windows.LazyProc
	wdShutdown    *windows.LazyProc
	wdClose       *windows.LazyProc
)

func loadDivert(path string) error {
	divertOnce.Do(func() {
		dll := windows.NewLazyDLL(path)
		wdOpen = dll.NewProc("WinDivertOpen")
		wdRecv = dll.NewProc("WinDivertRecv")
		wdShutdown = dll.NewProc("WinDivertShutdown")
		wdClose = dll.NewProc("WinDivertClose")
		divertLoadErr = dll.Load()
	})
	return divertLoadErr
}

func openDivertSniffer(root string) (uintptr, error) {
	dllPath := filepath.Join(BinDir(root), "WinDivert.dll")
	if _, err := os.Stat(dllPath); err != nil {
		return 0, fmt.Errorf("WinDivert.dll не найден в сборке Zapret")
	}
	if err := loadDivert(dllPath); err != nil {
		return 0, sniffOpenError(err)
	}
	filter, err := syscall.BytePtrFromString("(tcp or udp)")
	if err != nil {
		return 0, sniffOpenError(err)
	}
	const flags = windivertFlagSniff | windivertFlagRecvOnly | windivertFlagNoInstall
	priority := int16(-1000)
	r, _, callErr := wdOpen.Call(
		uintptr(unsafe.Pointer(filter)),
		0,
		uintptr(priority),
		uintptr(flags),
	)
	runtime.KeepAlive(filter)
	if r == 0 || r == ^uintptr(0) {
		if callErr == nil || callErr == syscall.Errno(0) {
			return 0, sniffOpenError(fmt.Errorf("WinDivertOpen"))
		}
		return 0, sniffOpenError(callErr)
	}
	return r, nil
}

func shutdownDivert(handle uintptr) {
	if handle == 0 || wdShutdown == nil {
		return
	}
	_, _, _ = wdShutdown.Call(handle, 1)
}

func closeDivert(handle uintptr) {
	if handle == 0 || wdClose == nil {
		return
	}
	_, _, _ = wdClose.Call(handle)
}

func readDivertPacket(handle uintptr, buf, addr []byte) (int, bool) {
	if handle == 0 || wdRecv == nil || len(buf) == 0 || len(addr) == 0 {
		return 0, false
	}
	var n uint32
	r, _, _ := wdRecv.Call(
		handle,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)),
		uintptr(unsafe.Pointer(&addr[0])),
	)
	if r == 0 {
		return 0, false
	}
	if int(n) > len(buf) {
		n = uint32(len(buf))
	}
	return int(n), true
}
