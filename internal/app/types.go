package app

import "github.com/lichenxin/lemusic/internal/model"

// Version is the application version, injected from build/config.yml at startup.
var Version = "dev"

// Info describes the running application.
type Info struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	OutDir  string `json:"outDir"`
}

// SearchProgress is emitted while searching.
type SearchProgress struct {
	Kind    string `json:"kind"` // search | serror
	Source  string `json:"source"`
	Count   int    `json:"count,omitempty"`
	Hidden  int    `json:"hidden,omitempty"`
	Message string `json:"message,omitempty"`
}

// SearchSourceResult is emitted as soon as one search source finishes or
// reaches its time budget.
type SearchSourceResult struct {
	Index      int             `json:"index"`
	Source     string          `json:"source"`
	Rows       []model.SongRow `json:"rows"`
	Hits       int             `json:"hits"`
	Hidden     int             `json:"hidden"`
	DurationMs int             `json:"durationMs"`
	TimedOut   bool            `json:"timedOut,omitempty"`
}

// SearchDone is emitted when a search finishes.
type SearchDone struct {
	Rows       []model.SongRow `json:"rows"`
	Hits       int             `json:"hits"`
	Hidden     int             `json:"hidden"`
	DurationMs int             `json:"durationMs"`
	Cancelled  bool            `json:"cancelled,omitempty"`
	Error      string          `json:"error,omitempty"`
}

// DownloadTask is the UI-facing snapshot of one download job.
type DownloadTask struct {
	Job    model.SongRow `json:"job"`
	Status string        `json:"status"`
	Got    int           `json:"got"`
	Total  int           `json:"total"`
	Path   string        `json:"path"`
	Err    string        `json:"err,omitempty"`
	Lyric  bool          `json:"lyric,omitempty"`
}

// DownloadEvent is emitted during batch downloads.
type DownloadEvent struct {
	Kind       string        `json:"kind"`
	Job        int           `json:"job"`
	Bytes      int           `json:"bytes,omitempty"`
	Total      int           `json:"total,omitempty"`
	Path       string        `json:"path,omitempty"`
	Err        string        `json:"err,omitempty"`
	Task       *DownloadTask `json:"task,omitempty"`
	Done       int           `json:"done"`
	Fail       int           `json:"fail"`
	LyricCount int           `json:"lyricCount"`
}

// DownloadDone is emitted when all workers finish.
type DownloadDone struct {
	Done       int    `json:"done"`
	Fail       int    `json:"fail"`
	LyricCount int    `json:"lyricCount"`
	Cancelled  bool   `json:"cancelled,omitempty"`
	Error      string `json:"error,omitempty"`
}

// PlayerLyrics is emitted when the current track's lyrics change.
type PlayerLyrics struct {
	Index   int       `json:"index"`
	Title   string    `json:"title"`
	Lines   []string  `json:"lines"`
	Secs    []float64 `json:"secs"`
	WtLine  []int     `json:"wtLine"`
	WtSec   []float64 `json:"wtSec"`
	WtEnd   []float64 `json:"wtEnd"`
	Untimed bool      `json:"untimed"`
	Shift   float64   `json:"shift"`
	Mode    string    `json:"mode"`
	LrcPath string    `json:"lrcPath,omitempty"`
}

// PlayerState is the periodic player snapshot for the UI.
type PlayerState struct {
	Index          int      `json:"index"`
	Playing        bool     `json:"playing"`
	Streaming      bool     `json:"streaming"`
	StreamOpened   bool     `json:"streamOpened"`
	Waiting        bool     `json:"waiting"`
	Position       float64  `json:"position"`
	Duration       float64  `json:"duration"`
	Ratio          float64  `json:"ratio"`
	Volume         int      `json:"volume"`
	Muted          bool     `json:"muted"`
	LoopMode       int      `json:"loopMode"`
	BufRatio       float64  `json:"bufRatio"`
	Name           string   `json:"name"`
	Err            string   `json:"err,omitempty"`
	LyricIndex     int      `json:"lyricIndex"`
	LyricSung      float64  `json:"lyricSung"`
	Queue          []string `json:"queue"`
	Locals         []string `json:"locals"`
	QueueLocalOnly bool     `json:"queueLocalOnly"`
}

// PlayerProgress is the lightweight high-frequency playback update emitted
// while playing/waiting/streaming. Queue data comes from player:state instead.
type PlayerProgress struct {
	Index        int     `json:"index"`
	Playing      bool    `json:"playing"`
	Streaming    bool    `json:"streaming"`
	StreamOpened bool    `json:"streamOpened"`
	Waiting      bool    `json:"waiting"`
	Position     float64 `json:"position"`
	Duration     float64 `json:"duration"`
	Ratio        float64 `json:"ratio"`
	BufRatio     float64 `json:"bufRatio"`
	LyricIndex   int     `json:"lyricIndex"`
	LyricSung    float64 `json:"lyricSung"`
	Err          string  `json:"err,omitempty"`
}

// StatusEvent is a transient status line message.
type StatusEvent struct {
	Text string `json:"text"`
}

// LocalFile is one local audio file.
type LocalFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Ext      string `json:"ext"`
	Playable bool   `json:"playable"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	HasLyric bool   `json:"hasLyric"`
}
