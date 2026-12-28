//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

// revealInFileManager 在非 Windows 平台打开文件管理器并定位该项（文件）。
func revealInFileManager(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// openFolderInFileManager 在非 Windows 平台直接打开目录。
func openFolderInFileManager(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
