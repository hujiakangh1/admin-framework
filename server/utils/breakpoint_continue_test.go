package utils

import (
	"os"
	"strings"
	"testing"
)

func TestChunkStorageRejectsUnsafeMetadata(t *testing.T) {
	store := ChunkStorage{Root: t.TempDir(), MaxFileSize: 16, MaxChunkSize: 8}
	for _, name := range []string{"../x.txt", `..\x.txt`, "/x.txt", `C:\x.txt`, "", ".", "CON.txt"} {
		if _, _, err := store.WriteChunk(1, strings.Repeat("a", 32), name, strings.Repeat("b", 32), 0, 1, MD5V([]byte("hello")), strings.NewReader("hello")); err == nil {
			t.Errorf("accepted unsafe filename %q", name)
		}
	}
	for _, digest := range []string{"../outside", "", strings.Repeat("z", 32)} {
		if _, _, err := store.WriteChunk(1, strings.Repeat("a", 32), "x.txt", digest, 0, 1, MD5V([]byte("hello")), strings.NewReader("hello")); err == nil {
			t.Errorf("accepted invalid digest %q", digest)
		}
	}
	for _, pair := range [][2]int{{-1, 1}, {1, 1}, {0, 0}, {0, 17}} {
		if _, _, err := store.WriteChunk(1, strings.Repeat("a", 32), "x.txt", strings.Repeat("b", 32), pair[0], pair[1], MD5V([]byte("hello")), strings.NewReader("hello")); err == nil {
			t.Errorf("accepted invalid index/total %v", pair)
		}
	}
}

func TestChunkStorageSizeDigestAndOwnerIsolation(t *testing.T) {
	store := ChunkStorage{Root: t.TempDir(), MaxFileSize: 16, MaxChunkSize: 8}
	session := strings.Repeat("a", 32)
	if _, _, err := store.WriteChunk(1, session, "x.txt", MD5V([]byte("hello")), 0, 1, MD5V([]byte("hello")), strings.NewReader("123456789")); err == nil {
		t.Fatal("oversized chunk accepted")
	}
	if _, _, err := store.WriteChunk(1, session, "x.txt", MD5V([]byte("hello")), 0, 1, MD5V([]byte("wrong")), strings.NewReader("hello")); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	p1, _, err := store.WriteChunk(1, session, "x.txt", MD5V([]byte("hello")), 0, 1, MD5V([]byte("hello")), strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	p2, _, err := store.WriteChunk(2, session, "x.txt", MD5V([]byte("hello")), 0, 1, MD5V([]byte("hello")), strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatal("different owners share a chunk path")
	}
	if err := store.RemoveSession(1, session); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatal("removing owner 1 affected owner 2", err)
	}
}

func TestChunkStorageMergeValidatesCompleteOrderedContent(t *testing.T) {
	store := ChunkStorage{Root: t.TempDir(), MaxFileSize: 16, MaxChunkSize: 8}
	session, name, digest := strings.Repeat("a", 32), "x.txt", MD5V([]byte("helloworld"))
	for index, content := range []string{"hello", "world"} {
		if _, _, err := store.WriteChunk(1, session, name, digest, index, 2, MD5V([]byte(content)), strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.MergeChunks(1, session, name, digest, 3); err == nil {
		t.Fatal("missing chunk accepted")
	}
	if _, err := store.MergeChunks(1, session, name, strings.Repeat("b", 32), 2); err == nil {
		t.Fatal("incorrect final digest accepted")
	}
	for attempt := 0; attempt < 2; attempt++ {
		path, err := store.MergeChunks(1, session, name, digest, 2)
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != "helloworld" {
			t.Fatalf("merge %d returned %q", attempt, content)
		}
		os.Remove(path)
	}
}
