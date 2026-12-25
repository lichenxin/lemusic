package audio

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

// OutputSampleRate is the fixed rate at which the global speaker is initialized.
const OutputSampleRate = beep.SampleRate(44100)

var (
	speakerOnce sync.Once
	speakerErr  error
)

func initSpeaker() error {
	speakerOnce.Do(func() {
		speakerErr = speaker.Init(OutputSampleRate, int(OutputSampleRate)/10)
	})
	return speakerErr
}

type gainStreamer struct {
	s      beep.Streamer
	volume atomic.Uint64 // math.Float64bits
}

func newGainStreamer(s beep.Streamer, v float64) *gainStreamer {
	g := &gainStreamer{s: s}
	g.setVolume(v)
	return g
}

func (g *gainStreamer) setVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	g.volume.Store(floatBits(v))
}

func (g *gainStreamer) Stream(samples [][2]float64) (int, bool) {
	n, ok := g.s.Stream(samples)
	v := bitsFloat(g.volume.Load())
	if v != 1 {
		for i := 0; i < n; i++ {
			samples[i][0] *= v
			samples[i][1] *= v
		}
	}
	return n, ok
}

func (g *gainStreamer) Err() error {
	if e, ok := g.s.(interface{ Err() error }); ok {
		return e.Err()
	}
	return nil
}

type countStreamer struct {
	s      beep.Streamer
	frames *atomic.Int64
	ended  *atomic.Bool
}

func (c *countStreamer) Stream(samples [][2]float64) (int, bool) {
	n, ok := c.s.Stream(samples)
	c.frames.Add(int64(n))
	if !ok || n < len(samples) {
		c.ended.Store(true)
		for i := n; i < len(samples); i++ {
			samples[i] = [2]float64{}
		}
		return len(samples), true
	}
	return n, true
}

func (c *countStreamer) Err() error {
	if e, ok := c.s.(interface{ Err() error }); ok {
		return e.Err()
	}
	return nil
}

// Sound is a beep/oto backed implementation of player.Sound.
type Sound struct {
	mu      sync.Mutex
	file    *os.File
	decoder beep.StreamSeekCloser
	format  beep.Format
	ctrl    *beep.Ctrl
	gain    *gainStreamer
	frames  *atomic.Int64
	ended   *atomic.Bool
	dur     float64
	vol     float64
	playing bool
	spawned bool
	closed  bool
}

// New returns a fresh Sound. It satisfies player.SoundFactory.
func New() *Sound {
	return &Sound{vol: 0.8, frames: new(atomic.Int64), ended: new(atomic.Bool)}
}

// Load decodes the file and prepares it for playback.
func (s *Sound) Load(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("sound is closed")
	}
	s.closeLocked()
	s.file = nil
	s.decoder = nil
	s.ctrl = nil
	s.gain = nil
	s.playing = false
	s.spawned = false
	s.ended.Store(false)
	s.frames.Store(0)
	s.dur = 0

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	var dec beep.StreamSeekCloser
	var format beep.Format
	switch ext {
	case ".mp3":
		dec, format, err = mp3.Decode(f)
	case ".flac":
		dec, format, err = flac.Decode(f)
	case ".wav":
		dec, format, err = wav.Decode(f)
	case ".ogg":
		dec, format, err = vorbis.Decode(f)
	default:
		_ = f.Close()
		return fmt.Errorf("unsupported audio format: %s", ext)
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	s.file = f
	s.decoder = dec
	s.format = format
	s.dur = float64(dec.Len()) / float64(format.SampleRate)

	// The gain/counter/resample pipeline is built lazily in Play/Seek so
	// Load does not allocate a pipeline that Play would immediately discard.
	s.ctrl = &beep.Ctrl{Paused: true}
	return nil
}

// Play starts or resumes playback.
func (s *Sound) Play() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctrl == nil {
		return errors.New("no audio loaded")
	}
	if err := initSpeaker(); err != nil {
		return err
	}
	if !s.spawned {
		s.ctrl.Paused = false
		s.ctrl.Streamer = s.currentPipelineLocked()
		// speaker.Play acquires the speaker lock itself.
		speaker.Play(s.ctrl)
		s.spawned = true
	} else {
		speaker.Lock()
		if s.ctrl.Streamer == nil {
			s.ctrl.Streamer = s.currentPipelineLocked()
		}
		s.ctrl.Paused = false
		speaker.Unlock()
	}
	s.playing = true
	return nil
}

// currentPipelineLocked rebuilds the streamer chain (used after Seek).
func (s *Sound) currentPipelineLocked() beep.Streamer {
	var stream beep.Streamer = s.decoder
	if s.format.SampleRate != OutputSampleRate {
		stream = beep.Resample(2, s.format.SampleRate, OutputSampleRate, stream)
	}
	s.gain = newGainStreamer(stream, s.vol)
	return &countStreamer{s: s.gain, frames: s.frames, ended: s.ended}
}

// Stop pauses playback while preserving the current position.
func (s *Sound) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctrl == nil {
		return nil
	}
	speaker.Lock()
	s.ctrl.Paused = true
	speaker.Unlock()
	s.playing = false
	return nil
}

// Position returns the current playback position in seconds.
func (s *Sound) Position() float64 {
	frames := s.frames.Load()
	return float64(frames) / float64(OutputSampleRate)
}

// Duration returns the total track duration in seconds.
func (s *Sound) Duration() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dur
}

// SetVolume sets linear volume in [0,1].
func (s *Sound) SetVolume(v float64) error {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	s.mu.Lock()
	s.vol = v
	g := s.gain
	s.mu.Unlock()
	if g != nil {
		speaker.Lock()
		g.setVolume(v)
		speaker.Unlock()
	}
	return nil
}

// Seek moves playback to sec, rebuilding the pipeline at the new source offset.
func (s *Sound) Seek(sec float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.decoder == nil || s.ctrl == nil {
		return errors.New("no audio loaded")
	}
	if sec < 0 {
		sec = 0
	}
	if s.dur > 0 && sec > s.dur {
		sec = s.dur
	}
	if s.playing {
		if err := initSpeaker(); err != nil {
			return err
		}
	}
	target := int(sec * float64(s.format.SampleRate))

	// Hold the speaker lock across the decoder seek and pipeline swap so the
	// audio thread never touches the decoder concurrently. The Ctrl stays
	// mounted in the mixer and is never re-added, preventing duplicate entries.
	speaker.Lock()
	if err := s.decoder.Seek(target); err != nil {
		speaker.Unlock()
		return err
	}
	s.frames.Store(int64(sec * float64(OutputSampleRate)))
	s.ended.Store(false)
	s.ctrl.Paused = true
	s.ctrl.Streamer = s.currentPipelineLocked()
	if s.playing {
		s.ctrl.Paused = false
	}
	spawned := s.spawned
	speaker.Unlock()

	if s.playing && !spawned {
		speaker.Play(s.ctrl)
		s.spawned = true
	}
	return nil
}

// IsAtEnd reports whether the decoder exhausted its stream.
func (s *Sound) IsAtEnd() bool {
	if s.ended.Load() {
		return true
	}
	s.mu.Lock()
	d := s.dur
	s.mu.Unlock()
	return d > 0 && s.Position() >= d
}

// Close releases file handles and removes the sound from the mixer.
func (s *Sound) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closeLocked()
	s.closed = true
	return nil
}

func (s *Sound) closeLocked() {
	if s.spawned && s.ctrl != nil {
		speaker.Lock()
		s.ctrl.Paused = true
		s.ctrl.Streamer = nil
		speaker.Unlock()
		s.spawned = false
	}
	if s.decoder != nil {
		_ = s.decoder.Close()
		s.decoder = nil
	}
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
}

// floatBits/bitsFloat isolate atomic float64 storage.
func floatBits(v float64) uint64 {
	return mathFloat64bits(v)
}
func bitsFloat(b uint64) float64 {
	return mathFloat64frombits(b)
}

func mathFloat64bits(f float64) uint64     { return math.Float64bits(f) }
func mathFloat64frombits(b uint64) float64 { return math.Float64frombits(b) }
