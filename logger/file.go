package logger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// fileBackend checks rotation immediately before each write. This keeps timer
// and goroutine lifecycles out of the backend; an idle file rotates on its next
// write rather than at the wall-clock boundary itself.
type fileBackend struct {
	mu sync.Mutex

	filename   string
	maxSize    int64
	maxLines   int64
	maxFiles   int
	daily      bool
	hourly     bool
	maxDays    int
	maxHours   int
	perm       os.FileMode
	dirPerm    os.FileMode
	rotatePerm os.FileMode
	file       *os.File
	size       int64
	lines      int64
	openedAt   time.Time
	closed     bool
	cleanupErr error
}

func newFileBackend(option map[string]string) (Backend, error) {
	filename := strings.TrimSpace(option["filename"])
	if filename == "" {
		return nil, fmt.Errorf("logger: file filename is required")
	}
	b := &fileBackend{
		filename:   filename,
		maxFiles:   0,
		perm:       0o644,
		dirPerm:    0o755,
		rotatePerm: 0o640,
		maxDays:    7,
		maxHours:   24 * 7,
	}
	var err error
	if b.maxSize, err = parseIntOption(option, "max_size", 0); err != nil {
		return nil, err
	}
	if b.maxLines, err = parseIntOption(option, "max_lines", 0); err != nil {
		return nil, err
	}
	maxFiles, err := parseIntOption(option, "max_files", 0)
	if err != nil {
		return nil, err
	}
	b.maxFiles = int(maxFiles)
	maxDays, err := parseIntOption(option, "max_days", int64(b.maxDays))
	if err != nil {
		return nil, err
	}
	b.maxDays = int(maxDays)
	maxHours, err := parseIntOption(option, "max_hours", int64(b.maxHours))
	if err != nil {
		return nil, err
	}
	b.maxHours = int(maxHours)
	if b.daily, err = parseBoolOption(option, "daily", false); err != nil {
		return nil, err
	}
	if b.hourly, err = parseBoolOption(option, "hourly", false); err != nil {
		return nil, err
	}
	if b.daily && b.hourly {
		return nil, fmt.Errorf("logger: daily and hourly rotation are mutually exclusive")
	}
	if b.perm, err = parseModeOption(option, "perm", b.perm); err != nil {
		return nil, err
	}
	if b.dirPerm, err = parseModeOption(option, "dir_perm", b.dirPerm); err != nil {
		return nil, err
	}
	if b.rotatePerm, err = parseModeOption(option, "rotate_perm", b.rotatePerm); err != nil {
		return nil, err
	}
	if b.maxSize < 0 || b.maxLines < 0 || b.maxFiles < 0 || b.maxDays < 0 || b.maxHours < 0 {
		return nil, fmt.Errorf("logger: file limits cannot be negative")
	}
	if err := b.open(time.Now()); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *fileBackend) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, ErrClosed
	}
	now := time.Now()
	if b.shouldRotate(len(p), now) {
		if err := b.rotate(now); err != nil {
			return 0, err
		}
	}
	n, err := b.file.Write(p)
	b.size += int64(n)
	b.lines += int64(bytes.Count(p[:n], []byte{'\n'}))
	return n, err
}

func (b *fileBackend) Flush(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.file == nil {
		return b.cleanupErr
	}
	return errors.Join(b.cleanupErr, b.file.Sync())
}

func (b *fileBackend) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	if b.file == nil {
		b.closed = true
		return b.cleanupErr
	}
	// Sync errors are reported after Close still releases the descriptor. Mark
	// the backend closed in either case; a canceled context before this point
	// leaves the backend open so cleanup can be retried.
	closeErr := errors.Join(b.file.Sync(), b.file.Close())
	b.file = nil
	b.closed = true
	return errors.Join(b.cleanupErr, closeErr)
}

func (b *fileBackend) shouldRotate(incoming int, now time.Time) bool {
	if b.size > 0 && b.maxSize > 0 && b.size+int64(incoming) > b.maxSize {
		return true
	}
	if b.lines > 0 && b.maxLines > 0 && b.lines >= b.maxLines {
		return true
	}
	if b.hourly {
		return !now.Truncate(time.Hour).Equal(b.openedAt.Truncate(time.Hour))
	}
	if b.daily {
		year, month, day := now.Date()
		openYear, openMonth, openDay := b.openedAt.Date()
		return year != openYear || month != openMonth || day != openDay
	}
	return false
}

func (b *fileBackend) open(now time.Time) error {
	if err := os.MkdirAll(filepath.Dir(b.filename), b.dirPerm); err != nil {
		return err
	}
	file, err := os.OpenFile(b.filename, os.O_WRONLY|os.O_APPEND|os.O_CREATE, b.perm)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Chmod(b.perm); err != nil {
		_ = file.Close()
		return err
	}
	var lines int64
	if b.maxLines > 0 && info.Size() > 0 {
		lines, err = countLines(b.filename)
		if err != nil {
			_ = file.Close()
			return err
		}
	}
	// The existing modification time drives the first rotation after restart;
	// using now here could keep a stale daily file open.
	openedAt := info.ModTime()
	if openedAt.IsZero() {
		openedAt = now
	}

	// Publish the new state only after every initialization step succeeds.
	b.file = file
	b.size = info.Size()
	b.lines = lines
	b.openedAt = openedAt
	return nil
}

func (b *fileBackend) rotate(now time.Time) error {
	// Close before renaming for platforms with mandatory file locking. Every
	// failure before the new active file is opened attempts to reopen the old
	// path so later writes can recover.
	closeErr := b.file.Close()
	b.file = nil
	if closeErr != nil {
		return errors.Join(closeErr, b.open(now))
	}

	layout := b.rotationLayout()
	rotated, err := b.rotatedName(b.openedAt.Format(layout))
	if err != nil {
		return errors.Join(err, b.open(now))
	}
	if err := os.Rename(b.filename, rotated); err != nil {
		return errors.Join(err, b.open(now))
	}
	if err := os.Chmod(rotated, b.rotatePerm); err != nil {
		return errors.Join(err, b.open(now))
	}
	if err := b.open(now); err != nil {
		return err
	}
	// Retention is maintenance, not part of accepting the current record. Keep
	// writing and surface any cleanup failure through Flush and Close.
	b.cleanupErr = b.cleanup(now)
	return nil
}

func (b *fileBackend) rotationLayout() string {
	if b.hourly {
		return "2006010215"
	}
	if b.daily {
		return "2006-01-02"
	}
	return "20060102150405"
}

func (b *fileBackend) rotatedName(timestamp string) (string, error) {
	ext := filepath.Ext(b.filename)
	base := strings.TrimSuffix(b.filename, ext)
	if ext == "" {
		ext = ".log"
	}
	prefix := base + "." + timestamp
	candidate := prefix + ext
	for index := 1; ; index++ {
		_, err := os.Stat(candidate)
		switch {
		case os.IsNotExist(err):
			return candidate, nil
		case err != nil:
			return "", fmt.Errorf("logger: inspect rotated file %q: %w", candidate, err)
		}
		candidate = fmt.Sprintf("%s.%03d%s", prefix, index, ext)
	}
}

func (b *fileBackend) cleanup(now time.Time) error {
	if b.maxFiles == 0 && !b.daily && !b.hourly {
		return nil
	}
	entries, err := os.ReadDir(filepath.Dir(b.filename))
	if err != nil {
		return fmt.Errorf("logger: read rotation directory: %w", err)
	}
	type rotatedFile struct {
		name    string
		modTime time.Time
	}
	var files []rotatedFile
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if name == filepath.Base(b.filename) || entry.IsDir() || !b.isRotatedFile(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			errs = append(errs, fmt.Errorf("logger: inspect retained log %q: %w", name, err))
			continue
		}
		files = append(files, rotatedFile{name: name, modTime: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.After(files[j].modTime) })
	for index, file := range files {
		expired := b.daily && b.maxDays > 0 && file.modTime.Add(time.Duration(b.maxDays)*24*time.Hour).Before(now)
		expired = expired || b.hourly && b.maxHours > 0 && file.modTime.Add(time.Duration(b.maxHours)*time.Hour).Before(now)
		if expired || b.maxFiles > 0 && index >= b.maxFiles {
			path := filepath.Join(filepath.Dir(b.filename), file.name)
			if err := os.Remove(path); err != nil {
				errs = append(errs, fmt.Errorf("logger: remove retained log %q: %w", path, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (b *fileBackend) isRotatedFile(name string) bool {
	originalExt := filepath.Ext(b.filename)
	ext := originalExt
	if ext == "" {
		ext = ".log"
	}
	base := filepath.Base(strings.TrimSuffix(b.filename, originalExt))
	prefix := base + "."
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ext) {
		return false
	}
	stem := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ext)
	parts := strings.Split(stem, ".")
	if len(parts) == 0 || len(parts) > 2 {
		return false
	}
	if _, err := time.Parse(b.rotationLayout(), parts[0]); err != nil {
		return false
	}
	if len(parts) == 2 {
		if len(parts[1]) != 3 {
			return false
		}
		for _, digit := range parts[1] {
			if digit < '0' || digit > '9' {
				return false
			}
		}
	}
	return true
}

func countLines(filename string) (int64, error) {
	file, err := os.Open(filename)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	buffer := make([]byte, 32*1024)
	var count int64
	for {
		n, err := file.Read(buffer)
		count += int64(bytes.Count(buffer[:n], []byte{'\n'}))
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

func parseIntOption(option map[string]string, name string, defaultValue int64) (int64, error) {
	value := option[name]
	if value == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("logger: invalid file option %s=%q", name, value)
	}
	return parsed, nil
}

func parseBoolOption(option map[string]string, name string, defaultValue bool) (bool, error) {
	value := option[name]
	if value == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("logger: invalid file option %s=%q", name, value)
	}
	return parsed, nil
}

func parseModeOption(option map[string]string, name string, defaultValue os.FileMode) (os.FileMode, error) {
	value := option[name]
	if value == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseUint(value, 8, 32)
	if err != nil {
		return 0, fmt.Errorf("logger: invalid file option %s=%q", name, value)
	}
	return os.FileMode(parsed), nil
}

func init() {
	mustRegister("file", newFileBackend)
}
