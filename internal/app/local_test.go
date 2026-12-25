package app

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanLocalDir(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "晴天 - 周杰伦.mp3"))
	writeTestFile(t, filepath.Join(root, "晴天 - 周杰伦.lrc"))
	writeTestFile(t, filepath.Join(root, "纯音乐.flac"))
	writeTestFile(t, filepath.Join(root, "video.mp4"))
	writeTestFile(t, filepath.Join(root, "song.m4a"))
	writeTestFile(t, filepath.Join(root, "@incomplete.mp3"))
	writeTestFile(t, filepath.Join(root, ".hidden.mp3"))
	writeTestFile(t, filepath.Join(root, "sub", "夜色 - 梁静茹.wav"))
	writeTestFile(t, filepath.Join(root, "sub", "夜色 - 梁静茹.lrcx"))
	writeTestFile(t, filepath.Join(root, "sub", "lossless.ape"))
	writeTestFile(t, filepath.Join(root, "sub", ".hidden_dir", "secret.mp3"))

	svc := &Service{}
	all, err := svc.ScanLocalDir(root, true)
	if err != nil {
		t.Fatalf("ScanLocalDir recursive: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("recursive scan got %d files, want 3: %+v", len(all), all)
	}
	byName := map[string]LocalFile{}
	for _, f := range all {
		byName[f.Name] = f
	}
	sunny, ok := byName["晴天 - 周杰伦.mp3"]
	if !ok || sunny.Title != "晴天" || sunny.Artist != "周杰伦" || sunny.Ext != "mp3" || !sunny.HasLyric {
		t.Fatalf("sunny metadata wrong: %+v", sunny)
	}
	inst, ok := byName["纯音乐.flac"]
	if !ok || inst.Title != "纯音乐" || inst.Artist != "" || inst.Ext != "flac" || inst.HasLyric {
		t.Fatalf("instrumental metadata wrong: %+v", inst)
	}
	night, ok := byName["夜色 - 梁静茹.wav"]
	if !ok || night.Title != "夜色" || night.Artist != "梁静茹" || night.Ext != "wav" || !night.HasLyric {
		t.Fatalf("nested metadata wrong: %+v", night)
	}
	if filepath.Dir(night.Path) != filepath.Join(root, "sub") {
		t.Fatalf("nested path wrong: %q", night.Path)
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Path > all[i].Path {
			t.Fatalf("result not sorted: %q > %q", all[i-1].Path, all[i].Path)
		}
	}

	top, err := svc.ScanLocalDir(root, false)
	if err != nil {
		t.Fatalf("ScanLocalDir non-recursive: %v", err)
	}
	if len(top) != 2 {
		t.Fatalf("non-recursive scan got %d files, want 2: %+v", len(top), top)
	}

	downloaded := svc.ListLocalFiles(root)
	foundM4a := false
	for _, f := range downloaded {
		if f.Name == "song.m4a" {
			foundM4a = true
		}
		if f.Name == "@incomplete.mp3" || f.Name == ".hidden.mp3" {
			t.Fatalf("hidden/@ file should be skipped: %+v", f)
		}
	}
	if !foundM4a {
		t.Fatalf("ListLocalFiles should keep m4a entries")
	}

	if _, err := svc.ScanLocalDir(filepath.Join(root, "missing"), true); err == nil {
		t.Fatalf("missing dir should return error")
	}
	if _, err := svc.ScanLocalDir("", true); err == nil {
		t.Fatalf("empty dir should return error")
	}
}
