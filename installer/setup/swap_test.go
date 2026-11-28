package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapPreservesBuildAndSettings(t *testing.T) {
	base := t.TempDir()
	active, staged, backup := filepath.Join(base, "dist"), filepath.Join(base, "stage"), filepath.Join(base, "backup")
	settings := filepath.Join(base, "settings.json")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(path, text string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != text {
			t.Fatalf("%s: %q %v", path, got, err)
		}
	}
	write(active, "old")
	write(settings, "settings")
	if err := swap(active, staged, backup); err == nil {
		t.Fatal("missing replacement accepted")
	}
	expect(active, "old")
	write(staged, "alpha")
	if err := swap(active, staged, backup); err != nil {
		t.Fatal(err)
	}
	expect(active, "alpha")
	expect(backup, "old")
	expect(settings, "settings")
	write(staged, "alpha2")
	previous := filepath.Join(base, "alpha1")
	if err := swap(active, staged, previous); err != nil {
		t.Fatal(err)
	}
	expect(active, "alpha2")
	expect(previous, "alpha")
	expect(backup, "old")
	if err := swap(active, backup, staged); err != nil {
		t.Fatal(err)
	}
	expect(active, "old")
	expect(staged, "alpha2")
	expect(settings, "settings")
}

func TestNumericVersions(t *testing.T) {
	if !newerVersion("1.0.10", "1.0.9") || newerVersion("1.2", "1.2.0") {
		t.Fatal("unexpected Discord version ordering")
	}
}

func TestEmptyDirectory(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "dist")
	if empty, err := emptyDirectory(path); err != nil || empty {
		t.Fatalf("missing path: empty=%t err=%v", empty, err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if empty, err := emptyDirectory(path); err != nil || !empty {
		t.Fatalf("empty directory: empty=%t err=%v", empty, err)
	}
	if err := os.WriteFile(filepath.Join(path, "renderer.js"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if empty, err := emptyDirectory(path); err != nil || empty {
		t.Fatalf("non-empty directory: empty=%t err=%v", empty, err)
	}
}
