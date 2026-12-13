package goutils

import (
	"os"
	"regexp"
)

var (
	linuxAbsolutePathPattern   = regexp.MustCompile(`^(/[^/<>:"|?*\r\n]+)+/?$|^/$`)
	windowsAbsolutePathPattern = regexp.MustCompile(`^/*[a-zA-Z]:[\\/](?:[^<>:"/\\|?*\r\n]+[\\/])*[^<>:"/\\|?*\r\n]*$`)
	relativePathPattern        = regexp.MustCompile(`^[^/<>:"|?*\r\n]+(?:/[^/<>:"|?*\r\n]+)*/?$`)
)

// IsAbsoluteLinuxPath 判断路径是否为格式合法的 Linux 绝对路径。
// 该函数校验完整路径，仅以一个斜杠开头但包含非法字符或空目录层级时返回 false。
func IsAbsoluteLinuxPath(path string) bool {
	return linuxAbsolutePathPattern.MatchString(path)
}

// IsAbsoluteWindowsPath 判断路径是否为格式合法的 Windows 绝对路径。
// 支持反斜杠和正斜杠分隔符，并兼容以斜杠开头的盘符路径。
func IsAbsoluteWindowsPath(path string) bool {
	return windowsAbsolutePathPattern.MatchString(path)
}

// IsAbsolutePath 判断路径是否为格式合法的 Linux 或 Windows 绝对路径。
func IsAbsolutePath(path string) bool {
	return IsAbsoluteLinuxPath(path) || IsAbsoluteWindowsPath(path)
}

// IsValidRelativePath 判断路径是否为格式合法的相对路径。
// 支持当前目录、上级目录、正斜杠和反斜杠，空路径及包含非法字符的路径返回 false。
func IsValidRelativePath(path string) bool {
	return relativePathPattern.MatchString(path)
}

// IsValidLinuxPath 判断路径是否为格式合法的 Linux 绝对路径或相对路径。
func IsValidLinuxPath(path string) bool {
	return IsAbsoluteLinuxPath(path) || IsValidRelativePath(path)
}

// IsValidWindowsPath 判断路径是否为格式合法的 Windows 绝对路径或相对路径。
func IsValidWindowsPath(path string) bool {
	return IsAbsoluteWindowsPath(path) || IsValidRelativePath(path)
}

// IsValidPath 判断路径是否为格式合法的 Linux 或 Windows 绝对路径或相对路径。
func IsValidPath(path string) bool {
	return IsAbsoluteLinuxPath(path) || IsAbsoluteWindowsPath(path) || IsValidRelativePath(path)
}

// PathExists 判断指定路径的文件或目录是否存在。
func PathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// FileExists 判断指定路径是否存在且为普通文件。
func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// DirExists 判断指定路径是否存在且为目录。
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
