package store

import (
	"slices"
	"syscall"
)

// Names only for the tests of this package (sqlite_test.go, package
// store_test): Go compiles this file only when testing the package; the
// program and the tests of other packages do not see it.

// ForeignKeyCheck is foreignKeyCheck for the tests.
var ForeignKeyCheck = foreignKeyCheck

// FullDriveAfter makes backup files fail with "no space left on device"
// after n bytes, like a full drive; the returned function undoes it.
func FullDriveAfter(n int64) func() {
	old := createBackupFile
	createBackupFile = func(p string) (backupFile, error) {
		f, err := old(p)
		if err != nil {
			return nil, err
		}
		return &fullFile{f, n}, nil
	}
	return func() { createBackupFile = old }
}

// fullFile accepts left bytes, then reports a full drive.
type fullFile struct {
	backupFile
	left int64
}

func (f *fullFile) Write(b []byte) (int, error) {
	if int64(len(b)) > f.left {
		n, _ := f.backupFile.Write(b[:f.left])
		f.left = 0
		return n, syscall.ENOSPC
	}
	f.left -= int64(len(b))
	return f.backupFile.Write(b)
}

// SilentlyBadCopies makes backup files lose one byte in the middle without
// an error, like a faulty drive; the returned function undoes it.
func SilentlyBadCopies() func() {
	old := createBackupFile
	createBackupFile = func(p string) (backupFile, error) {
		f, err := old(p)
		if err != nil {
			return nil, err
		}
		return &badFile{backupFile: f}, nil
	}
	return func() { createBackupFile = old }
}

// badFile drops the second byte it is given and reports it written.
type badFile struct {
	backupFile
	seen int64
}

func (f *badFile) Write(b []byte) (int, error) {
	if f.seen <= 1 && f.seen+int64(len(b)) > 1 {
		i := 1 - f.seen
		f.seen += int64(len(b))
		if _, err := f.backupFile.Write(append(slices.Clone(b[:i]), b[i+1:]...)); err != nil {
			return 0, err
		}
		return len(b), nil
	}
	f.seen += int64(len(b))
	return f.backupFile.Write(b)
}
