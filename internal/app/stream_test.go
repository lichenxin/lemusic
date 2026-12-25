package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lichenxin/lemusic/internal/download"
)

func TestStaleStreamEventIgnoredAfterSwitch(t *testing.T) {
	svc := NewService()
	defer svc.Shutdown()
	dir := t.TempDir()

	svc.pMu.Lock()
	svc.pl.SetQueue([]string{"Old - a", "New - b"}, []string{"", ""}, []string{"Old - a", "New - b"}, dir)
	if !svc.pl.PlayIndex(0) {
		svc.pMu.Unlock()
		t.Fatal("play old track failed")
	}
	oldEpoch := svc.pl.StreamEpoch
	svc.pMu.Unlock()

	svc.streamMu.Lock()
	svc.streamGen = 7
	svc.streamRunning = true
	svc.streamIndex = 0
	svc.streamEpoch = oldEpoch
	svc.streamTag = "Old - a"
	svc.streamOutDir = dir
	svc.streamDirNow = dir
	svc.streamMu.Unlock()

	svc.pMu.Lock()
	if !svc.pl.PlayIndex(1) {
		svc.pMu.Unlock()
		t.Fatal("switch to new track failed")
	}
	svc.pMu.Unlock()

	svc.handleStreamEvent(7, download.Event{Kind: "start", Path: filepath.Join(dir, "@old.mp3")})
	svc.handleStreamEvent(7, download.Event{Kind: "progress", Bytes: 500, Total: 1000})
	svc.handleStreamEvent(7, download.Event{Kind: "done", Path: filepath.Join(dir, "@old.mp3")})

	svc.pMu.Lock()
	defer svc.pMu.Unlock()
	if svc.pl.Index != 1 {
		t.Fatalf("index = %d, want 1", svc.pl.Index)
	}
	if svc.pl.StreamPath != "" || svc.pl.StreamOpened || svc.pl.StreamGot != 0 || svc.pl.StreamTotal != 0 || svc.pl.StreamDone {
		t.Fatalf("stale events polluted new track: path=%q opened=%v got=%d total=%d done=%v",
			svc.pl.StreamPath, svc.pl.StreamOpened, svc.pl.StreamGot, svc.pl.StreamTotal, svc.pl.StreamDone)
	}
	if svc.pl.LocalAt(1) != "" {
		t.Fatalf("stale done overwrote new track local path: %q", svc.pl.LocalAt(1))
	}
}

func TestMoveFileReplacesDestination(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "@song.mp3")
	dst := filepath.Join(dir, "song.mp3")
	if err := os.WriteFile(src, []byte("new-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := moveFile(src, dst); err != nil {
		t.Fatalf("moveFile: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new-data" {
		t.Fatalf("destination = %q, want new-data", data)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still exists after move: %v", err)
	}
}
