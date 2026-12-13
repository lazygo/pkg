package goutils

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestIsValudPath(t *testing.T) {
	validPaths := []string{
		"/valid/path/to/文件",                   // Example Linux-like path with Chinese
		"C:/valid/path/to/文件",                 // Example Windows path with Chinese using '/'
		"C:\\valid\\path\\to\\文件",             // Example Windows path with Chinese using '\'
		"/路径/包含/符号/!@#$%^&()`-_+'=",           // Linux-like path with symbols
		"C:/路径/包含/符号/!@#$%^&()",               // Windows path with symbols using '/'
		"C:\\路径\\包含\\符号\\!@😋#$%^&()",          // Windows path with symbols using '\'
		"/valid/path/with spaces/file",        // Linux-like path with spaces
		"C:/valid/path/with spaces/file",      // Windows path with spaces using '/'
		"C:\\valid\\path\\with spaces\\file",  // Windows path with spaces using '\'
		"/C:\\valid\\path\\with spaces\\file", // Windows path with spaces using '\'
		"relative/path/to/file",
		"./relative/path/to/file",
		"../relative/path/to/file",
		"file.txt",
		".",
		"..",
		"./",
		"../",
		"relative\\path\\to\\文件",
		".\\relative\\path\\to\\file",
		"..\\relative\\path\\to\\file",
	}

	invalidPaths := []string{
		"/invalid/path/<>/to/file",          // Invalid Linux-like path
		"C:/invalid/path/<>/file",           // Invalid Windows path using '/'
		"C:\\invalid\\path\\<>\\file",       // Invalid Windows path using '\'
		"relative//path/to/file",            // Relative path with an empty segment
		"relative/path/<>/file",             // Relative path with invalid characters
		"relative\\invalid|path",            // Relative Windows path with invalid characters
		"C:missing/slash/after/drive",       // Invalid Windows path missing slash after drive letter
		"/invalidpath/!@#$%^&()`-_+=:;'\"",  // Linux-like path with invalid characters
		"C:\\invalid|path\\with*characters", // Windows path with invalid characters
		"C:\\invalid|path\\with*characters", // Windows path with invalid characters
		"127.0.0.1:8080",                    // Windows path with invalid characters
	}

	fmt.Println("Valid Paths:")
	for _, path := range validPaths {
		fmt.Printf("Checking path: %s\n", path)
		if IsValidPath(path) {
			fmt.Println("Path is valid.")
		} else {
			fmt.Println("Path is invalid.")
			t.Error("Path is invalid.")
		}
	}

	fmt.Println("\nInvalid Paths:")
	for _, path := range invalidPaths {
		fmt.Printf("Checking path: %s\n", path)
		if IsValidPath(path) {
			fmt.Println("Path is valid.")
			t.Error("Path is valid.")
		} else {
			fmt.Println("Path is invalid.")
		}
	}
}

func TestIsValidPathRoot(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/", true},
		{"/usr/local/bin", true},
		{"/trailing/", true},
		{"/path with space/中文目录", true},
		{"usr/local", true},
		{"", false},
		{"C:\\Windows\\System32", true},
		{"C:/Windows/System32", true},
		{"C:\\", true},
		{"C:", false},
		{"/bad<name>", false},
		{"/usr//local", false},
		{"//server/share", false},
		{"C:/Windows//System32", false},
		{"C:\\\\Windows", false},
		{"/C:/Windows/System32", true},
	}
	for _, c := range cases {
		if got := IsValidPath(c.path); got != c.want {
			t.Errorf("IsValidPath(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestAbsolutePathChecks(t *testing.T) {
	tests := []struct {
		path    string
		linux   bool
		windows bool
	}{
		{path: "/usr/local", linux: true},
		{path: "/usr//local"},
		{path: "/bad<name>"},
		{path: "C:/Windows", windows: true},
		{path: `C:\Windows`, windows: true},
		{path: `C:\bad|path`},
		{path: "C:Windows"},
		{path: "relative/path"},
	}

	for _, tt := range tests {
		if got := IsAbsoluteLinuxPath(tt.path); got != tt.linux {
			t.Errorf("IsAbsoluteLinuxPath(%q) = %v, want %v", tt.path, got, tt.linux)
		}
		if got := IsAbsoluteWindowsPath(tt.path); got != tt.windows {
			t.Errorf("IsAbsoluteWindowsPath(%q) = %v, want %v", tt.path, got, tt.windows)
		}
		if got := IsAbsolutePath(tt.path); got != (tt.linux || tt.windows) {
			t.Errorf("IsAbsolutePath(%q) = %v, want %v", tt.path, got, tt.linux || tt.windows)
		}
	}
}

func TestValidPathChecks(t *testing.T) {
	tests := []struct {
		path     string
		linux    bool
		windows  bool
		relative bool
	}{
		{path: "relative/path", linux: true, windows: true, relative: true},
		{path: `..\file`, linux: true, windows: true, relative: true},
		{path: "/usr/local", linux: true},
		{path: "C:/Windows", windows: true},
		{path: ""},
		{path: "relative//path"},
		{path: "C:missing/slash"},
	}

	for _, tt := range tests {
		if got := IsValidLinuxPath(tt.path); got != tt.linux {
			t.Errorf("IsValidLinuxPath(%q) = %v, want %v", tt.path, got, tt.linux)
		}
		if got := IsValidWindowsPath(tt.path); got != tt.windows {
			t.Errorf("IsValidWindowsPath(%q) = %v, want %v", tt.path, got, tt.windows)
		}
		if got := IsValidRelativePath(tt.path); got != tt.relative {
			t.Errorf("IsValidRelativePath(%q) = %v, want %v", tt.path, got, tt.relative)
		}
		if got := IsValidPath(tt.path); got != (tt.linux || tt.windows) {
			t.Errorf("IsValidPath(%q) = %v, want %v", tt.path, got, tt.linux || tt.windows)
		}
	}
}

func TestFileSystemPathChecks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("content"), 0o600); err != nil {
		t.Fatalf("create test file: %v", err)
	}

	tests := []struct {
		name       string
		path       string
		pathExists bool
		file       bool
		dir        bool
	}{
		{name: "directory", path: dir, pathExists: true, dir: true},
		{name: "file", path: file, pathExists: true, file: true},
		{name: "missing", path: filepath.Join(dir, "missing")},
		{name: "empty", path: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PathExists(tt.path); got != tt.pathExists {
				t.Errorf("PathExists(%q) = %v, want %v", tt.path, got, tt.pathExists)
			}
			if got := FileExists(tt.path); got != tt.file {
				t.Errorf("FileExists(%q) = %v, want %v", tt.path, got, tt.file)
			}
			if got := DirExists(tt.path); got != tt.dir {
				t.Errorf("DirExists(%q) = %v, want %v", tt.path, got, tt.dir)
			}
		})
	}
}
