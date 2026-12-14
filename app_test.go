package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The Open panel asks for a folder. Which folder the user points at decides what happens: an entry
// (logbook.json in it) is opened, a logbook (a folder whose children are entries) is adopted, and
// anything else is reported instead of quietly opening nothing.
func TestClassifyFolder(t *testing.T) {
	root := t.TempDir()

	entry := filepath.Join(root, "12122026_Vlakplaas_GLeonard")
	if err := os.MkdirAll(filepath.Join(entry, "source_artefacts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entry, "logbook.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if kind, err := classifyFolder(entry); err != nil || kind != KindEntry {
		t.Errorf("an entry folder: %v %v", kind, err)
	}
	if kind, err := classifyFolder(root); err != nil || kind != KindLogbook {
		t.Errorf("a logbook folder: %v %v", kind, err)
	}

	empty := filepath.Join(root, "not-a-logbook")
	if err := os.MkdirAll(filepath.Join(empty, "loose-folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := classifyFolder(empty); err == nil {
		t.Error("a folder of strangers should be refused, not opened")
	}
	if _, err := classifyFolder(filepath.Join(root, "gone")); err == nil {
		t.Error("a folder that does not exist should be an error")
	}

	// a hidden folder holds no entries: it is not what makes a folder a logbook
	hidden := filepath.Join(root, "hidden")
	if err := os.MkdirAll(filepath.Join(hidden, ".trash", "12122026_x_y"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, ".trash", "12122026_x_y", "logbook.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := classifyFolder(hidden); err == nil {
		t.Error("only a visible folder with a document makes a logbook")
	}
}
