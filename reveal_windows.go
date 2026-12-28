//go:build windows

package main

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32        = windows.NewLazySystemDLL("shell32.dll")
	modOle32          = windows.NewLazySystemDLL("ole32.dll")
	procILCreateFrom  = modShell32.NewProc("ILCreateFromPathW")
	procILFree        = modShell32.NewProc("ILFree")
	procSHOpenAndSel  = modShell32.NewProc("SHOpenFolderAndSelectItems")
	procCoInitialize  = modOle32.NewProc("CoInitializeEx")
	procShellExecute  = modShell32.NewProc("ShellExecuteW")
)

// revealInFileManager 用 shell32 的 SHOpenFolderAndSelectItems 在资源管理器中
// 打开上级目录并选中该项（比 `explorer /select,` 参数解析可靠，支持网络盘）。
func revealInFileManager(path string) error {
	errCh := make(chan error, 1)
	go func() {
		// shell API 要求调用线程初始化 COM；锁定 OS 线程并初始化 STA
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procCoInitialize.Call(0, 2) // COINIT_APARTMENTTHREADED，已初始化时忽略返回值

		pidls, _, callErr := procILCreateFrom.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(path))))
		if pidls == 0 {
			errCh <- fmt.Errorf("无法定位路径: %v", callErr)
			return
		}
		defer procILFree.Call(pidls)

		ret, _, _ := procSHOpenAndSel.Call(pidls, 0, 0, 0)
		if ret != 0 {
			errCh <- fmt.Errorf("资源管理器返回错误（0x%x）", ret)
			return
		}
		errCh <- nil
	}()
	return <-errCh
}

// openFolderInFileManager 直接在资源管理器中打开目录本身。
func openFolderInFileManager(path string) error {
	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procCoInitialize.Call(0, 2)

		ret, _, _ := procShellExecute.Call(
			0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("open"))),
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(path))),
			0, 0, 1, // SW_SHOWNORMAL
		)
		if ret <= 32 {
			errCh <- fmt.Errorf("打开目录失败（返回 0x%x）", ret)
			return
		}
		errCh <- nil
	}()
	return <-errCh
}
