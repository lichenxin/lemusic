package player

// Sound is the abstract playback backend. The real audio implementation
// (oto/beep/miniaudio, etc.) is wired in later through a SoundFactory.
type Sound interface {
	Load(path string) error
	Play() error
	Stop() error
	Position() float64 // seconds
	Duration() float64 // seconds
	SetVolume(v float64) error
	Close() error
}

// SoundFactory creates a fresh Sound object for each load/rebuild.
type SoundFactory func() Sound

// SoundSeeker is an optional capability; backends that support seeking
// implement it so Player.SeekSeconds / SeekRatio can work.
type SoundSeeker interface {
	Seek(sec float64) error
}

// SoundEndChecker is an optional capability. When absent, Player treats
// position >= duration (with duration > 0) as end-of-track.
type SoundEndChecker interface {
	IsAtEnd() bool
}

func seekSound(s Sound, sec float64) bool {
	sk, ok := s.(SoundSeeker)
	if !ok {
		return false
	}
	return sk.Seek(sec) == nil
}

func soundAtEnd(s Sound) bool {
	if e, ok := s.(SoundEndChecker); ok {
		return e.IsAtEnd()
	}
	d := s.Duration()
	if d <= 0 {
		return false
	}
	return s.Position() >= d
}
