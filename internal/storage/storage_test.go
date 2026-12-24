package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

func TestLocalStoreSaveOpenDeleteAndRejectTraversal(t *testing.T) {
	store, err := NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := "dishes/ab/abcdef.jpg"
	want := []byte("sample image")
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
	if err := store.Save(context.Background(), "../outside", bytes.NewReader(want)); !errors.Is(err, ErrUnsafeKey) {
		t.Fatalf("traversal save error = %v, want ErrUnsafeKey", err)
	}
	if err := store.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(context.Background(), key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted file open error = %v, want ErrNotFound", err)
	}
}
