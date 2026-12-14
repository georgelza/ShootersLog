package httpserver

import (
	"os"
	"path/filepath"
)

func osCreateTemp(ext string) (*os.File, error) {
	return os.CreateTemp("", "logbook-*"+ext)
}

func tempName(f *os.File) string { return filepath.Base(f.Name()) }
