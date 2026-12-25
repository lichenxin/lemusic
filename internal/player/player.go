package player

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lichenxin/lemusic/internal/lyric"
)

const (
	LoopOff = 0 // stop when the list finishes
	LoopAll = 1 // wrap around to the first track
	LoopOne = 2 // repeat the current track
)

const (
	waitProbeTicks = 1
	autoHealTicks  = 8
	errOpenFailed  = "打不开这首音频（文件坏了？或本机没有可用的音频设备）"
)

// State is a read-only snapshot of the player state for hosts/UI.
type State struct {
	Index        int
	Playing      bool
	Streaming    bool
	StreamOpened bool
	Waiting      bool
	Volume       float64
	Muted        bool
	LoopMode     int
	Err          string
	EndedCount   int
}

// Player is the player state machine translated from player
type Player struct {
	List   []string  // scan-mode playlist (full local paths, filename-sorted)
	QName  []string  // queue display names (unsanitized)
	QLocal []string  // queue local paths ("" = not yet downloaded -> streaming)
	QTag   []string  // queue sanitized base names (for .lrc lookup)
	QDur   []float64 // optional expected full durations for streaming items
	OutDir string

	Index      int // current index (-1 = none)
	Playing    bool
	Volume     float64
	Muted      bool
	LoopMode   int
	Sound      Sound
	Err        string
	EndedCount int

	// Streaming (download-while-playing) state.
	Streaming        bool
	StreamPath       string
	StreamGot        int
	StreamTotal      int
	StreamDone       bool
	StreamDur        float64
	StreamBuiltDur   float64
	StreamBuiltBytes int
	StreamOpenPath   string
	StreamEpoch      uint64
	WantStream       bool
	WantIndex        int
	Waiting          bool
	WaitPos          float64
	WaitForSeek      bool
	WaitTicks        int
	LastGot          int
	OpenTicks        int
	ShadowPos        float64
	StreamOpened     bool

	// Lyrics (lazy-loaded).
	Lrc      lyric.Lrc
	LrcShift float64
	LrcFor   string
	LrcMtime int
	LrcSize  int
	LrcTried bool

	// Incremental scan state.
	ScanBusy    bool
	ScanPending []string
	ScanAt      int

	factory SoundFactory
}

// New creates a Player with the original defaults.
func New(factory SoundFactory) *Player {
	return &Player{
		Index:     -1,
		Volume:    0.8,
		LoopMode:  LoopAll,
		WantIndex: -1,
		LrcMtime:  -1,
		LrcSize:   -1,
		factory:   factory,
	}
}

// ==================== filesystem helpers ====================

func basename(p string) string {
	if p == "" {
		return ""
	}
	i := len(p) - 1
	for i >= 0 && (p[i] == '/' || p[i] == '\\') {
		i--
	}
	if i < 0 {
		return ""
	}
	p = p[:i+1]
	if j := strings.LastIndexAny(p, "/\\"); j >= 0 {
		p = p[j+1:]
	}
	return p
}

func extname(p string) string {
	b := basename(p)
	i := strings.LastIndexByte(b, '.')
	if i < 0 {
		return ""
	}
	return b[i:]
}

func foldName(path string) string {
	return strings.ToLower(basename(path))
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func fileSize(path string) int64 {
	if path == "" {
		return 0
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return 0
	}
	return st.Size()
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// ==================== list / scan ====================

// Scan scans a directory for audio files (sorted by filename).
func (p *Player) Scan(dir string) int {
	p.ScanBegin(dir)
	for p.ScanBusy {
		p.ScanStep(1000000)
	}
	return len(p.List)
}

// ScanBegin clears the list/queue and queues candidate audio files.
func (p *Player) ScanBegin(dir string) int {
	p.StopAll()
	p.QName = []string{}
	p.QLocal = []string{}
	p.QTag = []string{}
	p.List = []string{}
	p.Index = -1
	p.ScanBusy = false
	p.ScanPending = []string{}
	p.ScanAt = 0
	if !dirExists(dir) {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		nm := e.Name()
		if p.IsAudio(nm) {
			p.ScanPending = append(p.ScanPending, filepath.Join(dir, nm))
		}
	}
	if len(p.ScanPending) > 0 {
		p.ScanBusy = true
	}
	return len(p.ScanPending)
}

// ScanStep inserts up to budget pending files into List, sorted.
func (p *Player) ScanStep(budget int) int {
	if !p.ScanBusy {
		return 0
	}
	if budget < 1 {
		budget = 1
	}
	end := p.ScanAt + budget
	if end > len(p.ScanPending) {
		end = len(p.ScanPending)
	}
	for p.ScanAt < end {
		p.List = p.InsertSorted(p.List, p.ScanPending[p.ScanAt])
		p.ScanAt++
	}
	left := len(p.ScanPending) - p.ScanAt
	if left <= 0 {
		p.ScanPending = []string{}
		p.ScanAt = 0
		p.ScanBusy = false
		if len(p.List) > 0 {
			p.Index = 0
		}
	}
	return left
}

func (p *Player) IsScanning() bool { return p.ScanBusy }
func (p *Player) ScanFound() int   { return len(p.List) }
func (p *Player) ScanTotal() int {
	if !p.ScanBusy {
		return len(p.List)
	}
	return len(p.List) + (len(p.ScanPending) - p.ScanAt)
}

// IsAudio reports whether name looks like a playable audio file.
func (p *Player) IsAudio(name string) bool {
	if strings.HasPrefix(name, "@") {
		return false
	}
	e := extname(name)
	for _, x := range p.ExtCases() {
		if e == x {
			return true
		}
	}
	return false
}

func (p *Player) ExtCases() []string {
	return []string{".mp3", ".MP3", ".flac", ".FLAC", ".wav", ".WAV", ".ogg", ".OGG", ".m4a", ".M4A"}
}

// InsertSorted inserts path into arr by case-insensitive basename order.
func (p *Player) InsertSorted(arr []string, path string) []string {
	key := foldName(path)
	lo, hi := 0, len(arr)
	for lo < hi {
		mid := (lo + hi) / 2
		if foldName(arr[mid]) < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	arr = append(arr, "")
	copy(arr[lo+1:], arr[lo:])
	arr[lo] = path
	return arr
}

func (p *Player) FoldName(path string) string { return foldName(path) }

// SetList replaces the scan-mode list (direct assignment equivalent).
func (p *Player) SetList(paths []string) {
	p.List = append([]string(nil), paths...)
}

// ==================== queue / list accessors ====================

func (p *Player) SetQueue(names, localPaths, tags []string, outdir string) {
	p.StopAll()
	p.QName = names
	p.QLocal = localPaths
	p.QTag = tags
	p.QDur = nil
	p.OutDir = outdir
	p.Index = -1
	p.Err = ""
}

// SetDurations sets optional expected full durations for queue items.
func (p *Player) SetDurations(durs []float64) {
	p.QDur = append([]float64(nil), durs...)
}

func (p *Player) durHint() float64 {
	if p.Index >= 0 && p.Index < len(p.QDur) {
		return p.QDur[p.Index]
	}
	return 0
}

func (p *Player) applySoundDuration(d float64) {
	if d > 0 {
		p.StreamBuiltDur = d
	}
	if p.StreamDone {
		if d > 0 {
			p.StreamDur = d
		}
		return
	}
	if hint := p.durHint(); hint > 0 {
		if d > hint {
			p.StreamDur = d
		} else {
			p.StreamDur = hint
		}
		return
	}
	if d > p.StreamDur {
		p.StreamDur = d
	}
}

func (p *Player) SetLocals(localPaths []string) {
	if len(localPaths) == len(p.QName) {
		p.QLocal = localPaths
	}
}

func (p *Player) HasQueue() bool { return len(p.QName) > 0 }

func (p *Player) LocalAt(i int) string {
	if i < 0 || i >= len(p.QLocal) {
		return ""
	}
	return p.QLocal[i]
}

func (p *Player) LocalFileAt(i int) string {
	if p.HasQueue() {
		return p.LocalAt(i)
	}
	if i < 0 || i >= len(p.List) {
		return ""
	}
	return p.List[i]
}

func (p *Player) LocalCount() int {
	if p.HasQueue() {
		n := 0
		for _, v := range p.QLocal {
			if v != "" {
				n++
			}
		}
		return n
	}
	return len(p.List)
}

func (p *Player) TagAt(i int) string {
	if i < 0 || i >= len(p.QTag) {
		return ""
	}
	return p.QTag[i]
}

func (p *Player) Count() int {
	if p.HasQueue() {
		return len(p.QName)
	}
	return len(p.List)
}

func (p *Player) Current() string {
	if p.HasQueue() {
		return p.LocalAt(p.Index)
	}
	if p.Index < 0 || p.Index >= len(p.List) {
		return ""
	}
	return p.List[p.Index]
}

func (p *Player) CurrentName() string {
	if p.HasQueue() {
		return p.NameAt(p.Index)
	}
	c := p.Current()
	if c == "" {
		return ""
	}
	return basename(c)
}

func (p *Player) NameAt(i int) string {
	if p.HasQueue() {
		if i < 0 || i >= len(p.QName) {
			return ""
		}
		return p.QName[i]
	}
	if i < 0 || i >= len(p.List) {
		return ""
	}
	return basename(p.List[i])
}

func (p *Player) IndexOf(path string) int {
	if p.HasQueue() {
		if path == "" {
			return -1
		}
		for i, v := range p.QLocal {
			if v == path {
				return i
			}
		}
		return -1
	}
	b := basename(path)
	if b == "" {
		return -1
	}
	for i, v := range p.List {
		if basename(v) == b {
			return i
		}
	}
	return -1
}

// ==================== playback rules ====================

func (p *Player) NextIndexOnEnd() int {
	n := p.Count()
	if n == 0 {
		return -1
	}
	if p.LoopMode == LoopOne {
		return p.Index
	}
	nxt := p.Index + 1
	if nxt < n {
		return nxt
	}
	if p.LoopMode == LoopAll {
		return 0
	}
	return -1
}

func (p *Player) NextIndex() int {
	n := p.Count()
	if n == 0 {
		return -1
	}
	nxt := p.Index + 1
	if nxt >= n {
		if p.LoopMode == LoopOff {
			return -1
		}
		return 0
	}
	return nxt
}

func (p *Player) PrevIndex() int {
	n := p.Count()
	if n == 0 {
		return -1
	}
	prev := p.Index - 1
	if prev < 0 {
		if p.LoopMode == LoopOff {
			return -1
		}
		return n - 1
	}
	return prev
}

// ==================== transport ====================

func (p *Player) loadSound(path string) (Sound, error) {
	if p.factory == nil {
		return nil, os.ErrNotExist
	}
	s := p.factory()
	if s == nil {
		return nil, os.ErrNotExist
	}
	if err := s.Load(path); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (p *Player) PlayIndex(i int) bool {
	if p.HasQueue() {
		if i < 0 || i >= len(p.QName) {
			return false
		}
		if p.Sound != nil {
			_ = p.Sound.Stop()
		}
		p.ResetStream()
		p.Index = i
		p.Err = ""
		lp := p.LocalAt(i)
		if lp != "" && fileExists(lp) {
			return p.OpenLocal(lp)
		}
		p.Streaming = true
		p.StreamDone = false
		p.StreamGot = 0
		p.StreamTotal = 0
		p.StreamDur = 0
		p.StreamBuiltDur = 0
		p.StreamOpenPath = ""
		p.StreamPath = ""
		p.StreamDur = p.durHint()
		p.WantStream = true
		p.WantIndex = i
		p.Playing = true
		return true
	}
	if i < 0 || i >= len(p.List) {
		return false
	}
	if p.Sound != nil {
		_ = p.Sound.Stop()
	}
	p.ResetStream()
	p.Index = i
	return p.OpenLocal(p.List[i])
}

// PlayAt is an alias for PlayIndex.
func (p *Player) PlayAt(i int) bool { return p.PlayIndex(i) }

func (p *Player) OpenLocal(path string) bool {
	s, err := p.loadSound(path)
	if err != nil {
		p.Playing = false
		p.Err = errOpenFailed
		return false
	}
	_ = s.SetVolume(p.EffectiveVolume())
	_ = s.Play()
	p.SwapSound(s)
	p.Playing = true
	p.Err = ""
	p.OpenTicks = 0
	return true
}

// SwapSound installs the new Sound before closing the old one so the audio
// engine's reference count never drops to zero.
func (p *Player) SwapSound(s Sound) {
	old := p.Sound
	p.Sound = s
	if old != nil {
		_ = old.Close()
	}
}

func (p *Player) Pause() bool {
	if !p.Playing {
		return false
	}
	if p.Sound != nil {
		_ = p.Sound.Stop()
	}
	p.Playing = false
	return true
}

func (p *Player) Resume() bool {
	if p.Waiting {
		p.Playing = true
		return true
	}
	if p.Sound != nil && (!p.Streaming || p.StreamOpened) {
		if !soundAtEnd(p.Sound) || (p.Streaming && !p.StreamDone) {
			_ = p.Sound.Play()
			p.Playing = true
			return true
		}
		if p.Index >= 0 {
			return p.PlayIndex(p.Index)
		}
	}
	if p.Index < 0 && p.Count() > 0 {
		return p.PlayIndex(0)
	}
	return p.PlayIndex(p.Index)
}

func (p *Player) Play() bool {
	if p.Playing {
		return true
	}
	return p.Resume()
}

func (p *Player) Toggle() bool {
	if p.Playing {
		p.Pause()
		return true
	}
	return p.Resume()
}

func (p *Player) Next() bool {
	i := p.NextIndex()
	if i < 0 {
		return false
	}
	return p.PlayIndex(i)
}

func (p *Player) Prev() bool {
	i := p.PrevIndex()
	if i < 0 {
		return false
	}
	return p.PlayIndex(i)
}

func (p *Player) Stop() {
	if p.Sound != nil {
		_ = p.Sound.Stop()
	}
	p.Playing = false
}

func (p *Player) StopAll() {
	p.Stop()
	p.ResetStream()
}

func (p *Player) SeekSeconds(s float64) bool {
	if s < 0 {
		s = 0
	}
	if d := p.Duration(); d > 0 && s > d {
		s = d
	}
	if p.Streaming && !p.StreamDone && s > p.AvailSeconds()-0.3 {
		p.BeginWait(s, true)
		return true
	}
	if p.Streaming && p.StreamPath != "" &&
		(p.Sound == nil || !p.StreamOpened || p.StreamOpenPath != p.StreamPath || s > p.StreamBuiltDur) {
		if p.ResumeAt(s) {
			return true
		}
		if !p.StreamDone {
			p.BeginWait(s, true)
			return true
		}
		return false
	}
	if p.Sound == nil || (p.Streaming && !p.StreamOpened) {
		return false
	}
	if !seekSound(p.Sound, s) {
		return false
	}
	p.Waiting = false
	p.WaitForSeek = false
	p.WaitTicks = 0
	p.WaitPos = s
	p.ShadowPos = s
	_ = p.Sound.Play()
	p.Playing = true
	return true
}

// Seek is an alias for SeekSeconds.
func (p *Player) Seek(s float64) bool { return p.SeekSeconds(s) }

func (p *Player) SeekRatio(r float64) bool {
	d := p.Duration()
	if d <= 0 {
		return false
	}
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	return p.SeekSeconds(d * r)
}

func (p *Player) CanSeek() bool {
	if p.Streaming {
		return true
	}
	return p.Sound != nil && p.Index >= 0
}

func (p *Player) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.Volume = v
	if p.Sound != nil {
		_ = p.Sound.SetVolume(p.EffectiveVolume())
	}
}

func (p *Player) SetMuted(m bool) {
	p.Muted = m
	if p.Sound != nil {
		_ = p.Sound.SetVolume(p.EffectiveVolume())
	}
}

func (p *Player) EffectiveVolume() float64 {
	if p.Muted {
		return 0
	}
	return p.Volume
}

func (p *Player) SetLoop(mode int) {
	if mode < LoopOff {
		mode = LoopOff
	}
	if mode > LoopOne {
		mode = LoopOne
	}
	p.LoopMode = mode
}

func (p *Player) Duration() float64 {
	if p.Streaming {
		if p.StreamDur > 0 {
			return p.StreamDur
		}
		if !p.StreamOpened {
			return 0
		}
		if p.Sound == nil {
			return 0
		}
		return p.Sound.Duration()
	}
	if p.Sound == nil {
		return 0
	}
	return p.Sound.Duration()
}

func (p *Player) Position() float64 {
	if p.Waiting {
		return p.WaitPos
	}
	if p.Streaming && !p.StreamOpened {
		return p.ShadowPos
	}
	if p.Sound == nil {
		if p.Streaming {
			return p.ShadowPos
		}
		return 0
	}
	return p.Sound.Position()
}

func (p *Player) Ratio() float64 {
	d := p.Duration()
	if d <= 0 {
		return 0
	}
	r := p.Position() / d
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	return r
}

func (p *Player) State() State {
	return State{
		Index:        p.Index,
		Playing:      p.Playing,
		Streaming:    p.Streaming,
		StreamOpened: p.StreamOpened,
		Waiting:      p.Waiting,
		Volume:       p.Volume,
		Muted:        p.Muted,
		LoopMode:     p.LoopMode,
		Err:          p.Err,
		EndedCount:   p.EndedCount,
	}
}

// ==================== lyrics ====================

func (p *Player) LyricFile(base string) string {
	side := base + ".lrcx"
	if fileExists(side) {
		return side
	}
	return base + ".lrc"
}

func (p *Player) LrcPath() string {
	if p.HasQueue() {
		lp := p.LocalAt(p.Index)
		if lp != "" {
			return p.LyricFile(lyric.StripExt(lp))
		}
		tg := p.TagAt(p.Index)
		if p.OutDir == "" || tg == "" {
			return ""
		}
		return p.LyricFile(filepath.Join(p.OutDir, tg))
	}
	c := p.Current()
	if c == "" {
		return ""
	}
	return p.LyricFile(lyric.StripExt(c))
}

func (p *Player) EnsureLrc() {
	path := p.LrcPath()
	mt := -1
	sz := -1
	if path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			mt = int(st.ModTime().Unix())
			sz = int(st.Size())
		}
	}
	need := path != p.LrcFor || !p.LrcTried || mt != p.LrcMtime || sz != p.LrcSize
	if need {
		p.LrcFor = path
		p.LrcTried = true
		p.LrcMtime = mt
		p.LrcSize = sz
		p.Lrc = lyric.LrcFromText("")
		if path != "" && fileExists(path) {
			if data, err := os.ReadFile(path); err == nil {
				p.Lrc = lyric.LrcFromText(string(data))
			} else {
				p.Lrc = lyric.LrcFromText("")
			}
		}
	}
}

func (p *Player) LyricLines() []string {
	p.EnsureLrc()
	if len(p.Lrc.Texts) == 0 {
		return []string{"（这首没有歌词 —— 下载时勾上「同时下载歌词」就能带上）"}
	}
	return p.Lrc.Texts
}

func (p *Player) LyricPos() float64 {
	return p.Position() - p.LrcShift
}

func (p *Player) LyricIndex() int {
	p.EnsureLrc()
	return lyric.LrcIndexAt(p.Lrc.Secs, p.LyricPos())
}

func (p *Player) LyricSung() float64 {
	if p.Index < 0 {
		return 0
	}
	p.EnsureLrc()
	li := lyric.LrcIndexAt(p.Lrc.Secs, p.LyricPos())
	return p.lyricSungAt(li)
}

func (p *Player) lyricSungAt(li int) float64 {
	if p.Index < 0 {
		return 0
	}
	if li < 0 || li >= len(p.Lrc.Texts) {
		return 0
	}
	cnt := utf8.RuneCountInString(p.Lrc.Texts[li])
	if cnt <= 0 {
		return 0
	}
	pos := p.LyricPos()
	var ws, we []float64
	for k := 0; k < len(p.Lrc.WtLine); k++ {
		if p.Lrc.WtLine[k] == li {
			ws = append(ws, p.Lrc.WtSec[k])
			we = append(we, p.Lrc.WtEnd[k])
		}
	}
	if len(ws) > 0 {
		return lyric.WordSung(ws, we, pos, cnt)
	}
	return p.lyricProgressAt(li) * float64(cnt)
}

func (p *Player) LyricWordCount() int {
	p.EnsureLrc()
	return len(p.Lrc.WtLine)
}

func (p *Player) LyricCount() int {
	p.EnsureLrc()
	return len(p.Lrc.Secs)
}

func (p *Player) LyricUntimed() bool {
	p.EnsureLrc()
	return p.Lrc.Untimed
}

func (p *Player) LyricTextAt(i int) string {
	p.EnsureLrc()
	if i < 0 || i >= len(p.Lrc.Texts) {
		return ""
	}
	return p.Lrc.Texts[i]
}

func (p *Player) LyricTime(i int) float64 {
	p.EnsureLrc()
	if i < 0 || i >= len(p.Lrc.Secs) {
		return -1.0
	}
	return p.Lrc.Secs[i]
}

func (p *Player) LyricProgress() float64 {
	p.EnsureLrc()
	pos := p.LyricPos()
	i := lyric.LrcIndexAt(p.Lrc.Secs, pos)
	return p.lyricProgressAt(i)
}

func (p *Player) lyricProgressAt(i int) float64 {
	pos := p.LyricPos()
	if i < 0 {
		return 0
	}
	t0 := p.Lrc.Secs[i]
	t1 := t0 + 4.0
	if i+1 < len(p.Lrc.Secs) {
		t1 = p.Lrc.Secs[i+1]
	}
	span := t1 - t0
	if span <= 0.05 {
		return 0
	}
	r := (pos - t0) / span
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	return r
}

// LyricStateCached computes the current lyric index / karaoke progress from
// the already-loaded Lrc without touching the filesystem. Callers should call
// EnsureLrc periodically (or on track change) to pick up lyric file changes.
func (p *Player) LyricStateCached() (index int, sung float64, progress float64, count int, wordCount int, lrcPath string) {
	pos := p.LyricPos()
	index = lyric.LrcIndexAt(p.Lrc.Secs, pos)
	progress = p.lyricProgressAt(index)
	sung = p.lyricSungAt(index)
	return index, sung, progress, len(p.Lrc.Secs), len(p.Lrc.WtLine), p.LrcFor
}

// ==================== streaming ====================

func (p *Player) TakeStreamRequest() int {
	if !p.WantStream {
		return -1
	}
	p.WantStream = false
	return p.WantIndex
}

func (p *Player) BeginStream(path string) {
	if !p.Streaming {
		return
	}
	p.StreamPath = path
	p.TryOpenStream()
}

func (p *Player) FeedBuffer(got, total int) {
	if !p.Streaming {
		return
	}
	p.StreamGot = got
	if total > 0 {
		p.StreamTotal = total
	}
	if !p.StreamOpened && !p.Waiting {
		p.TryOpenStream()
	}
}

func (p *Player) FinishStream(path string) {
	if !p.Streaming {
		return
	}
	p.StreamDone = true
	if path != "" {
		p.StreamPath = path
		if p.Index >= 0 && p.Index < len(p.QLocal) {
			p.QLocal[p.Index] = path
		}
	}
	if p.StreamTotal > 0 {
		p.StreamGot = p.StreamTotal
	}
	if p.Waiting {
		p.ResumeAt(p.WaitPos)
		return
	}
	if p.Playing && p.StreamPath != "" {
		if p.StreamOpened && p.StreamOpenPath == p.StreamPath {
			if sz := fileSize(p.StreamPath); sz > 0 && p.StreamBuiltBytes >= int(sz) {
				if p.Sound != nil {
					p.applySoundDuration(p.Sound.Duration())
				}
				return
			}
		}
		p.ResumeAt(p.Position())
	}
}

func (p *Player) FailStream(why string) {
	if why != "" {
		p.Err = why
	}
	if p.Streaming && p.StreamGot > 0 {
		p.Waiting = false
		p.StreamDone = true
		if p.Playing && !p.StreamOpened && p.StreamPath != "" {
			p.ResumeAt(p.ShadowPos)
		}
		return
	}
	p.Streaming = false
	p.Waiting = false
	p.Playing = false
	p.CloseSound()
}

func (p *Player) BufRatio() float64 {
	if p.StreamDone {
		return 1.0
	}
	if p.StreamTotal <= 0 {
		return 1.0
	}
	r := float64(p.StreamGot) / float64(p.StreamTotal)
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	return r
}

func (p *Player) AvailSeconds() float64 {
	d := p.Duration()
	if p.StreamDone {
		return d
	}
	return d * p.BufRatio()
}

func (p *Player) IsStreaming() bool { return p.Streaming }
func (p *Player) IsWaiting() bool   { return p.Waiting }

func (p *Player) TryOpenStream() {
	if !p.Streaming || p.StreamPath == "" || p.StreamOpened || p.Waiting {
		return
	}
	s, err := p.loadSound(p.StreamPath)
	if err != nil {
		return
	}
	p.applySoundDuration(s.Duration())
	_ = s.SetVolume(p.EffectiveVolume())
	_ = s.Play()
	p.SwapSound(s)
	p.StreamOpened = true
	p.StreamOpenPath = p.StreamPath
	p.StreamBuiltBytes = p.StreamGot
	p.Playing = true
	p.Err = ""
	p.OpenTicks = 0
}

func (p *Player) BeginWait(pos float64, forSeek bool) {
	p.WaitPos = pos
	p.ShadowPos = pos
	p.WaitForSeek = forSeek
	p.WaitTicks = 0
	p.LastGot = p.StreamGot
	p.Waiting = true
	p.Playing = true
	if p.Sound != nil {
		_ = p.Sound.Stop()
	}
}

func (p *Player) TickWait() {
	if !p.Playing {
		return
	}
	if p.StreamPath == "" {
		p.Waiting = false
		return
	}
	p.WaitTicks++
	if p.WaitTicks < waitProbeTicks {
		return
	}
	p.WaitTicks = 0
	if p.StreamDone {
		p.ResumeAt(p.WaitPos)
		return
	}
	if p.StreamGot <= p.LastGot {
		return
	}
	p.LastGot = p.StreamGot
	if p.WaitForSeek && p.WaitPos > p.AvailSeconds()-0.5 {
		return
	}
	if !p.ResumeAt(p.WaitPos) {
		p.Waiting = true
	}
}

func (p *Player) ResumeAt(pos float64) bool {
	if pos < 0 {
		pos = 0
	}
	if p.StreamPath == "" {
		p.StreamOpened = false
		p.Waiting = false
		p.WaitPos = pos
		p.ShadowPos = pos
		p.CloseSound()
		return false
	}
	s, err := p.loadSound(p.StreamPath)
	if err != nil {
		p.Waiting = true
		p.WaitTicks = 0
		p.StreamOpened = false
		p.StreamOpenPath = ""
		if p.Sound != nil {
			_ = p.Sound.Stop()
		}
		return false
	}
	if pos > 0 {
		if !seekSound(s, pos) {
			_ = s.Close()
			p.Waiting = true
			p.WaitTicks = 0
			p.StreamOpened = false
			p.StreamOpenPath = ""
			if p.Sound != nil {
				_ = p.Sound.Stop()
			}
			return false
		}
	}
	p.StreamOpened = false
	p.Waiting = false
	p.WaitPos = pos
	p.ShadowPos = pos
	p.applySoundDuration(s.Duration())
	_ = s.SetVolume(p.EffectiveVolume())
	if p.Sound != nil {
		_ = p.Sound.Stop()
	}
	_ = s.Play()
	p.SwapSound(s)
	p.StreamOpened = true
	p.StreamOpenPath = p.StreamPath
	p.StreamBuiltBytes = p.StreamGot
	p.Playing = true
	p.Err = ""
	p.OpenTicks = 0
	return true
}

func (p *Player) StreamPauseForRename() float64 {
	if !p.Streaming {
		return -1.0
	}
	if (p.Sound == nil || (p.Streaming && !p.StreamOpened)) && !p.Waiting {
		return -1.0
	}
	pos := p.Position()
	p.CloseSound()
	p.StreamOpened = false
	p.Waiting = false
	p.LastGot = p.StreamGot
	return pos
}

func (p *Player) StreamSwitched(path string, pos float64) {
	if p.Index >= 0 && p.Index < len(p.QLocal) {
		p.QLocal[p.Index] = path
	}
	if !p.Streaming {
		return
	}
	p.StreamPath = path
	p.StreamDone = true
	p.ShadowPos = pos
	p.WaitPos = pos
	if p.Playing {
		p.ResumeAt(pos)
		if p.Sound == nil && !p.Waiting {
			p.Waiting = true
			p.WaitTicks = 0
		}
	} else {
		p.Waiting = false
	}
}

func (p *Player) ResetStream() {
	p.StreamEpoch++
	p.Streaming = false
	p.StreamOpened = false
	p.StreamBuiltBytes = 0
	p.StreamBuiltDur = 0
	p.StreamOpenPath = ""
	p.StreamPath = ""
	p.StreamGot = 0
	p.StreamTotal = 0
	p.StreamDone = false
	p.StreamDur = 0
	p.WantStream = false
	p.WantIndex = -1
	p.Waiting = false
	p.WaitPos = 0
	p.WaitForSeek = false
	p.WaitTicks = 0
	p.LastGot = 0
	p.OpenTicks = 0
	p.ShadowPos = 0
}

// ==================== tick / close ====================

func (p *Player) Tick() {
	if p.Waiting {
		p.TickWait()
		return
	}
	if !p.Playing {
		return
	}
	if p.Sound == nil || (p.Streaming && !p.StreamOpened) {
		if p.Streaming && p.StreamPath != "" {
			p.OpenTicks++
			if p.OpenTicks >= autoHealTicks {
				p.OpenTicks = 0
				p.ResumeAt(p.ShadowPos)
			}
		}
		return
	}
	p.OpenTicks = 0
	p.ShadowPos = p.Sound.Position()
	p.applySoundDuration(p.Sound.Duration())
	if !soundAtEnd(p.Sound) {
		return
	}
	if p.Streaming && p.StreamGot > p.StreamBuiltBytes {
		p.ResumeAt(p.Position())
		return
	}
	if p.Streaming && !p.StreamDone {
		p.BeginWait(p.Position(), false)
		return
	}
	p.OnEnd()
}

// OnEnd applies the end-of-track rule and returns whether a next track was started.
func (p *Player) OnEnd() bool {
	i := p.NextIndexOnEnd()
	p.EndedCount++
	if i < 0 {
		p.Playing = false
		return false
	}
	return p.PlayIndex(i)
}

func (p *Player) CloseSound() {
	if p.Sound != nil {
		_ = p.Sound.Close()
	}
	p.Sound = nil
	p.StreamBuiltDur = 0
	p.StreamOpenPath = ""
}

func (p *Player) Close() {
	p.Stop()
	p.ResetStream()
	p.CloseSound()
}
