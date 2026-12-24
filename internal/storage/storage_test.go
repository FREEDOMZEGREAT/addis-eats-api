package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalStoreSavesOpensAndDeletesFiles(t *testing.T) {
	store, err := NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := "dishes/ab/abcdef.jpg"
	want := []byte("image bytes")
	if err := store.Save(context.Background(), key, bytes.NewReader(want)); err != nil {
		t.Fatal(err)
	}
	file, err := store.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("stored bytes = %q, want %q", got, want)
	}
	if err := store.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(context.Background(), key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open deleted file error = %v, want ErrNotFound", err)
	}
}

func TestLocalStoreRejectsKeysOutsideStorageRoot(t *testing.T) {
	root := t.TempDir()
	store, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside-upload")
	for _, key := range []string{"../outside-upload", `..\outside-upload`, filepath.VolumeName(root) + `\outside-upload`} {
		err := store.Save(context.Background(), key, bytes.NewReader([]byte("no")))
		if !errors.Is(err, ErrUnsafeKey) {
			t.Errorf("Save(%q) error = %v, want ErrUnsafeKey", key, err)
		}
	}
	if _, err := os.Stat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside path unexpectedly exists or cannot be checked: %v", err)
	}
}
