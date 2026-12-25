package audio

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func writeWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	const sampleRate = 44100
	samples := int(sampleRate * seconds)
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
	for i := 0; i < samples; i++ {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/sampleRate) * 1000)
		binary.LittleEndian.PutUint16(buf[44+i*2:], uint16(v))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDurationSeekPlay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tone.wav")
	writeWAV(t, path, 0.5)

	s := New()
	if err := s.Load(path); err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer s.Close()
	if d := s.Duration(); math.Abs(d-0.5) > 0.05 {
		t.Fatalf("Duration = %v, want 0.5", d)
	}
	if err := s.Seek(0.2); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if p := s.Position(); math.Abs(p-0.2) > 0.05 {
		t.Fatalf("Position after seek = %v", p)
	}
	if err := s.SetVolume(0.5); err != nil {
		t.Fatalf("SetVolume: %v", err)
	}
	if err := s.Play(); err != nil {
		t.Logf("Play not available on this host (skipping playback check): %v", err)
		return
	}
	_ = s.Stop()
}
