package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSilentWAV(t *testing.T, path string, samples int) {
	t.Helper()
	const sampleRate = 44100
	dataSize := samples * 2
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 1)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlayLocalFilesQueue(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "测试歌 - 歌手.wav")
	p2 := filepath.Join(dir, "第二首.wav")
	writeSilentWAV(t, p1, 4410)
	writeSilentWAV(t, p2, 4410)

	svc := NewService()
	defer svc.Shutdown()
	if !svc.PlayLocalFiles([]string{p1, p2}, 0) {
		t.Skip("audio output not available on this host")
	}
	st := svc.GetPlayerState()
	if st.Index != 0 || len(st.Queue) != 2 {
		t.Fatalf("queue state wrong: index=%d queue=%v", st.Index, st.Queue)
	}
	if !strings.Contains(st.Name, "测试歌 - 歌手") || st.Locals[0] != p1 {
		t.Fatalf("local queue names/paths wrong: name=%q locals=%v", st.Name, st.Locals)
	}
	if !svc.PlayLocalFiles([]string{p1, p2}, 1) {
		t.Fatalf("play second track failed")
	}
	st = svc.GetPlayerState()
	if st.Index != 1 || !strings.Contains(st.Name, "第二首") {
		t.Fatalf("second track state wrong: %+v", st)
	}
}
