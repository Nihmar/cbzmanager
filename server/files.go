package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// checkName accepts the name of an archive typed or uploaded by the user.
func badName(name string) bool {
	return name != filepath.Base(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00")
}

func checkName(name string) error {
	if badName(name) || !isArchive(name) || strings.TrimSuffix(name, filepath.Ext(name)) == "" {
		return userError("badname")
	}
	return nil
}

// writeNew creates p from memory, then reads it back from the disk. It never
// replaces a file and leaves nothing behind when it fails.
func writeNew(p string, data []byte) error {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = sameContent(p, sha256.Sum256(data))
	}
	if err != nil {
		os.Remove(p) // ours: O_EXCL created it a moment ago
	}
	return err
}

func sameContent(p string, want [32]byte) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	uncached(f)
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), want[:]) {
		return errors.New("the file on disk differs from what was written")
	}
	return nil
}
