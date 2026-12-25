package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lichenxin/lemusic/internal/audio"
	"github.com/lichenxin/lemusic/internal/download"
	"github.com/lichenxin/lemusic/internal/lyric"
	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/player"
	"github.com/lichenxin/lemusic/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Service is the root Wails bound service.
type Service struct {
	app *application.App

	mu       sync.Mutex
	settings store.Settings
	playRows []model.SongRow

	pMu sync.Mutex
	pl  *player.Player

	searchMu     sync.Mutex
	searchCancel context.CancelFunc
	searchBusy   bool
	searchGen    uint64

	dlMu sync.Mutex
	dl   *downloadState

	streamMu      sync.Mutex
	streamCh      chan download.Event
	streamCancel  context.CancelFunc
	streamRunning bool
	streamTag     string
	streamIndex   int
	streamOutDir  string
	streamDirNow  string
	streamGen     uint64
	streamEpoch   uint64

	emitMu      sync.Mutex
	stateEmitMu sync.Mutex

	lastStateSig  string
	lastLyricsKey string
	stateDirty    bool
	lyricTick     int
	histMu        sync.Mutex
	pendingHist   []store.HistoryRow
	lastHistFlush time.Time
	stopCh        chan struct{}
	tickerOnce    sync.Once
}

type downloadState struct {
	ctx          context.Context
	cancel       context.CancelFunc
	ctrls        []chan string
	tasks        []DownloadTask
	outDir       string
	flags        []string
	running      bool
	paused       bool
	cancelled    bool
	done         int
	fail         int
	lrc          int
	jobs         []model.SongRow
	lyricOnly    bool
	lastProgEmit map[int]time.Time
}

// NewService creates the service with settings loaded and a beep/oto player.
func NewService() *Service {
	st := store.LoadSettings()
	download.SetNameOrder(st.NameOrder)
	download.SetLyricMode(st.LyricMode)
	model.SetNameOrder(st.NameOrder)
	model.SetLyricMode(st.LyricMode)
	pl := player.New(func() player.Sound { return audio.New() })
	pl.SetVolume(float64(st.Volume) / 100.0)
	pl.SetLoop(st.Loop)
	return &Service{
		settings:    st,
		pl:          pl,
		streamIndex: -1,
		stopCh:      make(chan struct{}),
	}
}

// Attach wires the Wails app and starts the 120ms tick loop.
func (s *Service) Attach(app *application.App) {
	s.app = app
	s.tickerOnce.Do(func() {
		go s.tickLoop()
	})
}

func (s *Service) emit(name string, data any) {
	if s.app == nil {
		return
	}
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	s.app.Event.Emit(name, data)
}

func (s *Service) status(text string) {
	s.emit("app:status", StatusEvent{Text: text})
}

// ==================== app info ====================

func (s *Service) Info() Info {
	return Info{Name: "乐音乐", Version: Version, OutDir: s.OutDir()}
}

func (s *Service) defaultOutDir() string {
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, "Downloads", "乐音乐")
		}
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "downloads")
	}
	return "downloads"
}

func (s *Service) outDirLocked() string {
	if strings.TrimSpace(s.settings.Outdir) != "" {
		return s.settings.Outdir
	}
	return s.defaultOutDir()
}

func (s *Service) OutDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outDirLocked()
}

func (s *Service) streamDirLocked() string {
	if strings.TrimSpace(s.settings.CacheDir) != "" {
		return s.settings.CacheDir
	}
	return filepath.Join(s.outDirLocked(), "试听缓存")
}

// GetSources returns the source registry.
func (s *Service) GetSources() []download.SourceInfo {
	return download.Sources()
}

// DefaultSources returns the ids of all enabled sources.
func (s *Service) DefaultSources() []string {
	out := []string{}
	for _, src := range download.Sources() {
		if src.Enabled {
			out = append(out, src.ID)
		}
	}
	return out
}

// ==================== settings ====================

func (s *Service) GetSettings() store.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.settings
	cp.Sources = append([]string{}, s.settings.Sources...)
	return cp
}

func (s *Service) SaveSettings(next store.Settings) store.Settings {
	next.Workers = store.ClampWorkers(next.Workers)
	next.Limit = store.ClampLimit(next.Limit)
	next.Volume = store.ClampVolume(next.Volume)
	next.Loop = store.ClampLoop(next.Loop)
	next.FontScale = store.ClampFontScale(next.FontScale)
	next.NameOrder = store.ClampNameOrder(next.NameOrder)
	next.LyricMode = store.ClampLyricMode(next.LyricMode)
	if next.Sources == nil {
		next.Sources = []string{}
	}
	store.SaveSettings(next)
	download.SetNameOrder(next.NameOrder)
	download.SetLyricMode(next.LyricMode)
	model.SetNameOrder(next.NameOrder)
	model.SetLyricMode(next.LyricMode)
	s.mu.Lock()
	s.settings = next
	s.mu.Unlock()
	s.pMu.Lock()
	s.pl.SetVolume(float64(next.Volume) / 100.0)
	s.pl.SetLoop(next.Loop)
	s.pMu.Unlock()
	s.emit("settings:changed", next)
	return next
}

// PickDirectory opens the native directory picker.
func (s *Service) PickDirectory() (string, error) {
	if s.app == nil {
		return "", errors.New("app not ready")
	}
	return s.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle("选择输出目录").
		PromptForSingleSelection()
}

// PickMusicDirectory opens the native directory picker for a local music folder.
func (s *Service) PickMusicDirectory() (string, error) {
	if s.app == nil {
		return "", errors.New("app not ready")
	}
	return s.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle("选择本地音乐目录").
		PromptForSingleSelection()
}

// ==================== search ====================

// StartSearch begins a search in the background; progress and final results
// are delivered through search:progress / search:done events.
func (s *Service) StartSearch(query string, sources []string, limit int) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	s.mu.Lock()
	limit = store.ClampLimit(limit)
	if limit <= 0 {
		limit = store.ClampLimit(s.settings.Limit)
	}
	enabled := map[string]bool{}
	for _, src := range download.Sources() {
		if src.Enabled {
			enabled[src.ID] = true
		}
	}
	clean := []string{}
	seen := map[string]bool{}
	for _, src := range sources {
		if src == "" || seen[src] || !enabled[src] {
			continue
		}
		seen[src] = true
		clean = append(clean, src)
	}
	if len(clean) == 0 {
		for _, src := range download.Sources() {
			if src.Enabled {
				clean = append(clean, src.ID)
			}
		}
	}
	s.mu.Unlock()

	s.searchMu.Lock()
	if s.searchCancel != nil {
		s.searchCancel()
	}
	s.searchGen++
	gen := s.searchGen
	ctx, cancel := context.WithCancel(context.Background())
	s.searchCancel = cancel
	s.searchBusy = true
	s.searchMu.Unlock()

	isCurrent := func() bool {
		s.searchMu.Lock()
		defer s.searchMu.Unlock()
		return s.searchGen == gen
	}

	go func() {
		start := time.Now()
		var statsMu sync.Mutex
		hits, hidden := 0, 0
		rows := download.SearchEntryStream(ctx, clean, query, limit, download.SourceSearchTimeout, download.ProbeThreads,
			func(ev download.Event) {
				if !isCurrent() {
					return
				}
				switch ev.Kind {
				case "search":
					s.emit("search:progress", SearchProgress{Kind: "search", Source: ev.Source, Count: ev.Count, Hidden: ev.Hidden})
				case "serror":
					s.emit("search:progress", SearchProgress{Kind: "serror", Source: ev.Source, Message: ev.Err})
				}
			},
			func(index int, src string, srcRows []model.SongRow, srcHits, srcHidden int, timedOut bool, dur time.Duration) {
				if !isCurrent() || ctx.Err() != nil {
					return
				}
				statsMu.Lock()
				hits += srcHits
				hidden += srcHidden
				statsMu.Unlock()
				if srcRows == nil {
					srcRows = []model.SongRow{}
				}
				s.emit("search:source", SearchSourceResult{
					Index:      index,
					Source:     src,
					Rows:       srcRows,
					Hits:       srcHits,
					Hidden:     srcHidden,
					DurationMs: int(dur.Milliseconds()),
					TimedOut:   timedOut,
				})
			})
		s.searchMu.Lock()
		if s.searchGen == gen {
			s.searchBusy = false
		}
		s.searchMu.Unlock()
		// A newer search has taken over: drop this stale result silently.
		if !isCurrent() {
			return
		}
		if ctx.Err() != nil {
			s.emit("search:done", SearchDone{Rows: []model.SongRow{}, Cancelled: true})
			return
		}
		if rows == nil {
			rows = []model.SongRow{}
		}
		statsMu.Lock()
		totalHits, totalHidden := hits, hidden
		statsMu.Unlock()
		if totalHidden == 0 && totalHits > len(rows) {
			totalHidden = totalHits - len(rows)
		}
		s.emit("search:done", SearchDone{
			Rows:       rows,
			Hits:       len(rows),
			Hidden:     totalHidden,
			DurationMs: int(time.Since(start).Milliseconds()),
		})
	}()
}

// CancelSearch cancels an in-flight search.
func (s *Service) CancelSearch() bool {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.searchCancel != nil {
		s.searchCancel()
		s.searchCancel = nil
		return true
	}
	return false
}

// ==================== downloads ====================

// GetDownloadTasks returns the current batch's task snapshots.
func (s *Service) GetDownloadTasks() []DownloadTask {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	if s.dl == nil {
		return []DownloadTask{}
	}
	return append([]DownloadTask(nil), s.dl.tasks...)
}

// IsDownloading reports whether a download batch is running.
func (s *Service) IsDownloading() bool {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	return s.dl != nil && s.dl.running
}

// StartDownload starts a batch download in the background.
func (s *Service) StartDownload(jobs []model.SongRow, outDir string, lyric bool) ([]DownloadTask, error) {
	flags := []string{}
	if lyric {
		flags = append(flags, "lyric")
	}
	return s.startDownloadBatch(jobs, outDir, flags, false)
}

// StartDownloadLyricOnly downloads only the lyrics for the given jobs.
func (s *Service) StartDownloadLyricOnly(jobs []model.SongRow, outDir string) ([]DownloadTask, error) {
	return s.startDownloadBatch(jobs, outDir, []string{"lyriconly"}, true)
}

func (s *Service) startDownloadBatch(jobs []model.SongRow, outDir string, flags []string, lyricOnly bool) ([]DownloadTask, error) {
	if len(jobs) == 0 {
		return []DownloadTask{}, errors.New("没有要下载的歌")
	}
	s.dlMu.Lock()
	if s.dl != nil && s.dl.running {
		s.dlMu.Unlock()
		return nil, errors.New("已有下载任务进行中（请先暂停或取消）")
	}
	s.mu.Lock()
	if strings.TrimSpace(outDir) == "" {
		outDir = s.outDirLocked()
	}
	workers := store.ClampWorkers(s.settings.Workers)
	s.mu.Unlock()
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		s.dlMu.Unlock()
		return nil, fmt.Errorf("无法创建输出目录：%w", err)
	}
	tasks := make([]DownloadTask, len(jobs))
	for i, job := range jobs {
		tasks[i] = DownloadTask{Job: job, Status: "等待中"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	st := &downloadState{
		ctx:          ctx,
		cancel:       cancel,
		tasks:        tasks,
		outDir:       outDir,
		flags:        flags,
		jobs:         append([]model.SongRow(nil), jobs...),
		running:      true,
		lyricOnly:    lyricOnly,
		lastProgEmit: map[int]time.Time{},
	}
	n := download.Workers(len(jobs), workers)
	ctrls := make([]chan string, n)
	for k := 0; k < n; k++ {
		ctrls[k] = make(chan string, 64)
	}
	st.ctrls = ctrls
	s.dl = st
	s.dlMu.Unlock()

	var wg sync.WaitGroup
	for k := 0; k < n; k++ {
		ctrl := ctrls[k]
		wg.Add(1)
		go func(shard int, c chan string) {
			defer wg.Done()
			download.DownloadEntryShard(ctx, jobs, outDir, flags, shard, n, c, func(ev download.Event) {
				s.onDownloadEvent(st, ev)
			})
		}(k, ctrl)
	}
	go func() {
		wg.Wait()
		s.flushHistoryNow()
		s.dlMu.Lock()
		cancelled := st.cancelled
		done, fail, lrc := st.done, st.fail, st.lrc
		if s.dl == st {
			st.running = false
			st.paused = false
		}
		s.dlMu.Unlock()
		s.emit("download:done", DownloadDone{Done: done, Fail: fail, LyricCount: lrc, Cancelled: cancelled})
		if cancelled {
			s.status("已取消剩余任务（已下完的文件保留）")
		} else {
			s.status(fmt.Sprintf("下载结束：成功 %d / 失败 %d / 歌词 %d", done, fail, lrc))
		}
	}()
	return append([]DownloadTask(nil), tasks...), nil
}

func (s *Service) queueHistory(row store.HistoryRow) {
	s.histMu.Lock()
	s.pendingHist = append([]store.HistoryRow{row}, s.pendingHist...)
	s.histMu.Unlock()
}

func (s *Service) flushHistoryNow() {
	s.histMu.Lock()
	rows := s.pendingHist
	s.pendingHist = nil
	if len(rows) > 0 {
		s.lastHistFlush = time.Now()
	}
	s.histMu.Unlock()
	if len(rows) > 0 {
		store.AppendHistory(rows)
	}
}

func (s *Service) flushHistoryIfDue() {
	s.histMu.Lock()
	if len(s.pendingHist) == 0 {
		s.histMu.Unlock()
		return
	}
	if time.Since(s.lastHistFlush) < 500*time.Millisecond {
		s.histMu.Unlock()
		return
	}
	rows := s.pendingHist
	s.pendingHist = nil
	s.lastHistFlush = time.Now()
	s.histMu.Unlock()
	store.AppendHistory(rows)
}

func (s *Service) onDownloadEvent(st *downloadState, ev download.Event) {
	s.dlMu.Lock()
	var taskCopy *DownloadTask
	var histRow *store.HistoryRow
	emitEvent := true
	if s.dl == st {
		switch ev.Kind {
		case "resolve":
			s.setTaskStatusLocked(st, ev.Job, "取直链…")
		case "start":
			s.setTaskStatusLocked(st, ev.Job, "下载中…")
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				if ev.Total > 0 {
					st.tasks[ev.Job].Total = ev.Total
				}
				if ev.Path != "" {
					st.tasks[ev.Job].Path = ev.Path
				}
			}
		case "progress":
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				t := &st.tasks[ev.Job]
				t.Got = ev.Bytes
				if ev.Total > 0 {
					t.Total = ev.Total
				}
				if ev.Path != "" {
					t.Path = ev.Path
				}
			}
			if st.lastProgEmit == nil {
				st.lastProgEmit = map[int]time.Time{}
			}
			if prev, ok := st.lastProgEmit[ev.Job]; ok && time.Since(prev) < 150*time.Millisecond {
				emitEvent = false
			} else {
				st.lastProgEmit[ev.Job] = time.Now()
			}
		case "lyric":
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				t := &st.tasks[ev.Job]
				t.Lyric = true
				cur := t.Status
				if cur == "等待中" || cur == "下载中…" {
					t.Status = "歌词 " + model.FmtSize(ev.Bytes)
				} else {
					t.Status = cur + " +歌词"
				}
			}
			st.lrc++
		case "done":
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				t := &st.tasks[ev.Job]
				t.Got = ev.Bytes
				t.Total = ev.Bytes
				t.Status = "完成 " + model.FmtSize(ev.Bytes)
				t.Path = ev.Path
			}
			st.done++
			row := s.historyRowForLocked(st, ev.Job, "完成", ev.Path, ev.Bytes)
			histRow = &row
		case "fail":
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				t := &st.tasks[ev.Job]
				t.Status = "失败：" + ev.Err
				t.Err = ev.Err
			}
			st.fail++
			row := s.historyRowForLocked(st, ev.Job, "失败："+ev.Err, s.taskPathLocked(st, ev.Job), -1)
			histRow = &row
		case "cancelled":
			if ev.Job >= 0 && ev.Job < len(st.tasks) {
				t := &st.tasks[ev.Job]
				t.Status = "已取消"
			}
			row := s.historyRowForLocked(st, ev.Job, "已取消", s.taskPathLocked(st, ev.Job), -1)
			histRow = &row
		case "fatal":
			// fatal is batch-level; no job update
		}
		if ev.Job >= 0 && ev.Job < len(st.tasks) {
			tc := st.tasks[ev.Job]
			taskCopy = &tc
		}
		if !emitEvent {
			s.dlMu.Unlock()
			return
		}
		payload := DownloadEvent{
			Kind:       ev.Kind,
			Job:        ev.Job,
			Bytes:      ev.Bytes,
			Total:      ev.Total,
			Path:       ev.Path,
			Err:        ev.Err,
			Task:       taskCopy,
			Done:       st.done,
			Fail:       st.fail,
			LyricCount: st.lrc,
		}
		s.dlMu.Unlock()
		if histRow != nil {
			s.queueHistory(*histRow)
		}
		s.emit("download:event", payload)
		if ev.Kind == "fatal" {
			s.status("下载器出错：" + ev.Err)
		}
		return
	}
	s.dlMu.Unlock()
}

func (s *Service) setTaskStatusLocked(st *downloadState, idx int, status string) {
	if idx >= 0 && idx < len(st.tasks) {
		st.tasks[idx].Status = status
	}
}

func (s *Service) taskPathLocked(st *downloadState, idx int) string {
	if idx >= 0 && idx < len(st.tasks) {
		return st.tasks[idx].Path
	}
	return ""
}

func (s *Service) historyRowForLocked(st *downloadState, idx int, status, path string, nbytes int) store.HistoryRow {
	label := ""
	ext := ""
	if idx >= 0 && idx < len(st.jobs) {
		label = st.jobs[idx].Name + " - " + st.jobs[idx].Artist
		ext = st.jobs[idx].Ext
	}
	if st.lyricOnly {
		ext = "lrc"
	}
	size := "-"
	if nbytes > 0 {
		size = model.FmtSize(nbytes)
	}
	return store.MkHistoryRow(label, ext, size, status, path, int(time.Now().Unix()))
}

// PauseDownloads sends pause to every worker.
func (s *Service) PauseDownloads() bool {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	if s.dl == nil || !s.dl.running {
		return false
	}
	s.dl.paused = true
	for _, c := range s.dl.ctrls {
		select {
		case c <- "pause":
		default:
		}
	}
	return true
}

// ResumeDownloads resumes all paused workers.
func (s *Service) ResumeDownloads() bool {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	if s.dl == nil || !s.dl.running {
		return false
	}
	s.dl.paused = false
	for _, c := range s.dl.ctrls {
		select {
		case c <- "resume":
		default:
		}
	}
	return true
}

// CancelDownloads cancels all in-flight tasks.
func (s *Service) CancelDownloads() bool {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	if s.dl == nil || !s.dl.running {
		return false
	}
	s.dl.cancelled = true
	for _, c := range s.dl.ctrls {
		select {
		case c <- "cancel":
		default:
		}
	}
	if s.dl.cancel != nil {
		s.dl.cancel()
	}
	return true
}

// ==================== history ====================

func (s *Service) GetHistory() []store.HistoryRow {
	return store.LoadHistory()
}

func (s *Service) ClearHistory() bool {
	return store.ClearHistory()
}

func (s *Service) RemoveHistory(index int) bool {
	return store.RemoveHistoryAt(index)
}

// RenameHistoryFiles renames downloaded files according to filename order.
func (s *Service) RenameHistoryFiles(order string) [2]int {
	order = store.ClampNameOrder(order)
	res := store.RenameHistoryFiles(func(label string) string {
		return model.LabelBase(label, order)
	})
	if res[0] > 0 {
		s.syncLocals()
	}
	return res
}

// ==================== player ====================

// PlayTable replaces the player queue with rows and starts at row.
func (s *Service) PlayTable(rows []model.SongRow, row int, outDir string) bool {
	if row < 0 || row >= len(rows) {
		return false
	}
	s.mu.Lock()
	if strings.TrimSpace(outDir) == "" {
		outDir = s.outDirLocked()
	}
	streamDir := s.streamDirLocked()
	s.mu.Unlock()
	_ = os.MkdirAll(outDir, 0o755)
	names := make([]string, len(rows))
	tags := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name + " - " + r.Artist
		tags[i] = model.SanitizeFilename(model.NameBase(r.Name, r.Artist))
	}
	locals := download.ResolveLocals2(rows, outDir, streamDir)
	durs := make([]float64, len(rows))
	for i, r := range rows {
		if v, err := strconv.ParseFloat(strings.TrimSpace(r.Duration), 64); err == nil && v > 0 {
			durs[i] = v
		}
	}
	s.mu.Lock()
	s.playRows = append([]model.SongRow(nil), rows...)
	s.mu.Unlock()
	s.pMu.Lock()
	s.pl.SetQueue(names, locals, tags, outDir)
	s.pl.SetDurations(durs)
	ok := s.pl.PlayAt(row)
	s.pMu.Unlock()
	if !ok {
		s.status("打不开这首音频（文件坏了？或本机没有可用的音频设备）")
	} else {
		s.status(fmt.Sprintf("播放：%s（表里共 %d 首）", names[row], len(rows)))
	}
	s.resetLyricsKey()
	s.emitPlayerStateNow()
	return ok
}

func (s *Service) PlayerPause() bool {
	s.pMu.Lock()
	r := s.pl.Pause()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerResume() bool {
	s.pMu.Lock()
	r := s.pl.Resume()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerToggle() bool {
	s.pMu.Lock()
	r := s.pl.Toggle()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerNext() bool {
	s.pMu.Lock()
	r := s.pl.Next()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerPrev() bool {
	s.pMu.Lock()
	r := s.pl.Prev()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerStop() {
	s.pMu.Lock()
	s.pl.Stop()
	s.pMu.Unlock()
	s.emitPlayerStateNow()
}

func (s *Service) PlayerSeek(sec float64) bool {
	s.pMu.Lock()
	r := s.pl.SeekSeconds(sec)
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return r
}

func (s *Service) PlayerSetVolume(v int) bool {
	v = store.ClampVolume(v)
	s.pMu.Lock()
	s.pl.SetVolume(float64(v) / 100.0)
	s.pMu.Unlock()
	s.mu.Lock()
	next := s.settings
	s.mu.Unlock()
	next.Volume = v
	s.SaveSettings(next)
	return true
}

func (s *Service) PlayerSetLoop(mode int) bool {
	mode = store.ClampLoop(mode)
	s.pMu.Lock()
	s.pl.SetLoop(mode)
	s.pMu.Unlock()
	s.mu.Lock()
	next := s.settings
	s.mu.Unlock()
	next.Loop = mode
	s.SaveSettings(next)
	return true
}

func (s *Service) PlayerSetMuted(m bool) bool {
	s.pMu.Lock()
	s.pl.SetMuted(m)
	s.pMu.Unlock()
	s.emitPlayerStateNow()
	return true
}

// ==================== playback tick / streaming ====================

func (s *Service) tickLoop() {
	t := time.NewTicker(120 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-t.C:
			s.tick()
		}
	}
}

func (s *Service) tick() {
	s.pMu.Lock()
	idx := s.pl.TakeStreamRequest()
	epoch := s.pl.StreamEpoch
	s.pMu.Unlock()
	if idx >= 0 {
		s.startStream(idx, epoch)
	}
	s.maybeCancelStaleStream()
	s.drainStreamEvents()
	s.pMu.Lock()
	s.pl.Tick()
	s.pMu.Unlock()
	s.maybeCancelStaleStream()
	s.emitPlayerTick()
	s.flushHistoryIfDue()
}

func (s *Service) streamPlayerMatchesLocked(idx int, epoch uint64) bool {
	return s.pl.StreamEpoch == epoch && s.pl.Index == idx && s.pl.Streaming
}

func (s *Service) maybeCancelStaleStream() {
	s.streamMu.Lock()
	running := s.streamRunning
	idx := s.streamIndex
	epoch := s.streamEpoch
	cancel := s.streamCancel
	s.streamMu.Unlock()
	if !running || idx < 0 {
		return
	}
	s.pMu.Lock()
	stale := !s.streamPlayerMatchesLocked(idx, epoch)
	s.pMu.Unlock()
	if stale {
		if cancel != nil {
			cancel()
		}
		s.streamMu.Lock()
		if s.streamIndex == idx && s.streamEpoch == epoch {
			s.streamRunning = false
			s.streamCh = nil
			s.streamCancel = nil
			s.streamIndex = -1
			s.streamGen++
		}
		s.streamMu.Unlock()
	}
}

func (s *Service) startStream(idx int, epoch uint64) {
	s.mu.Lock()
	if idx < 0 || idx >= len(s.playRows) {
		s.mu.Unlock()
		return
	}
	job := s.playRows[idx]
	outDir := s.outDirLocked()
	streamDir := s.streamDirLocked()
	s.mu.Unlock()
	label := job.Name + " - " + job.Artist

	s.pMu.Lock()
	current := s.streamPlayerMatchesLocked(idx, epoch)
	alreadyLocal := current && s.pl.LocalAt(idx) != ""
	s.pMu.Unlock()
	if !current || alreadyLocal {
		return
	}
	if err := os.MkdirAll(streamDir, 0o755); err != nil {
		s.status("无法创建试听缓存目录：" + streamDir)
		return
	}
	s.streamMu.Lock()
	if s.streamRunning && s.streamIndex == idx && s.streamEpoch == epoch {
		s.streamMu.Unlock()
		return
	}
	if s.streamCancel != nil {
		s.streamCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan download.Event, 4096)
	s.streamCh = ch
	s.streamCancel = cancel
	s.streamRunning = true
	s.streamTag = label
	s.streamIndex = idx
	s.streamEpoch = epoch
	s.streamOutDir = outDir
	s.streamDirNow = streamDir
	s.streamGen++
	s.streamMu.Unlock()

	go func() {
		defer close(ch)
		download.DownloadEntry(ctx, []model.SongRow{job}, streamDir, []string{"lyric", "stream"}, nil, func(ev download.Event) {
			select {
			case ch <- ev:
			case <-ctx.Done():
			}
		})
	}()
	s.status("边下边播：" + label + "（正在下载，边下边听）")
}

func (s *Service) drainStreamEvents() {
	s.streamMu.Lock()
	ch := s.streamCh
	gen := s.streamGen
	s.streamMu.Unlock()
	if ch == nil {
		return
	}
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				s.streamMu.Lock()
				if s.streamCh == ch {
					s.streamCh = nil
					s.streamRunning = false
					s.streamCancel = nil
					s.streamIndex = -1
					s.streamGen++
				}
				s.streamMu.Unlock()
				return
			}
			s.handleStreamEvent(gen, ev)
		default:
			return
		}
	}
}

func (s *Service) moveStreamLyric(path, streamDir, outDir string) {
	if path == "" || streamDir == "" || outDir == "" || streamDir == outDir {
		return
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, lext := range []string{".lrc", ".lrcx"} {
		src := filepath.Join(streamDir, stem+lext)
		dst := filepath.Join(outDir, stem+lext)
		if _, err := os.Stat(src); err == nil {
			if _, err2 := os.Stat(dst); err2 != nil {
				_ = moveFile(src, dst)
			}
		}
	}
	s.markStateDirty()
}

func (s *Service) handleStreamEvent(gen uint64, ev download.Event) {
	s.streamMu.Lock()
	if s.streamGen != gen || !s.streamRunning {
		s.streamMu.Unlock()
		return
	}
	idx := s.streamIndex
	epoch := s.streamEpoch
	outDir := s.streamOutDir
	streamDir := s.streamDirNow
	tag := s.streamTag
	s.streamMu.Unlock()
	if idx < 0 {
		return
	}
	switch ev.Kind {
	case "start":
		if ev.Path != "" {
			s.pMu.Lock()
			if s.streamPlayerMatchesLocked(idx, epoch) {
				s.pl.BeginStream(ev.Path)
			}
			s.pMu.Unlock()
			s.markStateDirty()
		}
	case "progress":
		s.pMu.Lock()
		if s.streamPlayerMatchesLocked(idx, epoch) {
			s.pl.FeedBuffer(ev.Bytes, ev.Total)
		}
		s.pMu.Unlock()
	case "done":
		s.pMu.Lock()
		if !s.streamPlayerMatchesLocked(idx, epoch) {
			s.pMu.Unlock()
			return
		}
		p := ev.Path
		if p == "" {
			p = s.pl.StreamPath
		}
		finalPath := p
		base := filepath.Base(p)
		targetName := strings.TrimPrefix(base, "@")
		renameNeeded := targetName != base || (streamDir != "" && outDir != "" &&
			filepath.Clean(filepath.Dir(p)) == filepath.Clean(streamDir) &&
			filepath.Clean(streamDir) != filepath.Clean(outDir))
		if renameNeeded {
			pos := s.pl.StreamPauseForRename()
			s.pMu.Unlock()
			fin := filepath.Join(outDir, targetName)
			renamed := false
			if err := moveFile(p, fin); err == nil {
				finalPath = fin
				renamed = true
				// best-effort move sidecar lyrics next to the final audio
				if streamDir != "" && filepath.Clean(streamDir) != filepath.Clean(outDir) {
					stem := strings.TrimSuffix(targetName, filepath.Ext(targetName))
					for _, lext := range []string{".lrc", ".lrcx"} {
						src := filepath.Join(streamDir, stem+lext)
						dst := filepath.Join(outDir, stem+lext)
						if _, err := os.Stat(src); err == nil {
							if _, err2 := os.Stat(dst); err2 != nil {
								_ = moveFile(src, dst)
							}
						}
					}
				}
			}
			applied := false
			s.pMu.Lock()
			if s.streamPlayerMatchesLocked(idx, epoch) {
				if renamed {
					s.pl.StreamSwitched(fin, pos)
					s.pl.FinishStream(fin)
				} else {
					s.pl.FinishStream("")
				}
				applied = true
			}
			s.pMu.Unlock()
			if applied {
				s.syncLocals()
				s.status("整首下载完成：" + tag + "（可以随便拖了）")
			}
			return
		}
		s.pl.FinishStream(finalPath)
		s.pMu.Unlock()
		s.syncLocals()
		s.status("整首下载完成：" + tag + "（可以随便拖了）")
	case "fail", "fatal":
		errText := ev.Err
		if errText == "" {
			errText = "下载失败"
		}
		applied := false
		s.pMu.Lock()
		if s.streamPlayerMatchesLocked(idx, epoch) {
			s.pl.FailStream(errText)
			applied = true
		}
		s.pMu.Unlock()
		if applied {
			s.markStateDirty()
			s.status("这首的下载没成功：" + errText)
		}
	case "cancelled":
		if s.streamPlayerMatchesLocked(idx, epoch) {
			s.markStateDirty()
		}
	case "lyric":
		s.moveStreamLyric(ev.Path, streamDir, outDir)
	}
}

func moveFile(src, dst string) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	_ = os.Remove(dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(src)
	return nil
}

func (s *Service) syncLocals() {
	s.mu.Lock()
	rows := append([]model.SongRow(nil), s.playRows...)
	outDir := s.outDirLocked()
	streamDir := s.streamDirLocked()
	s.mu.Unlock()
	if len(rows) == 0 {
		return
	}
	locals := download.ResolveLocals2(rows, outDir, streamDir)
	s.pMu.Lock()
	s.pl.SetLocals(locals)
	s.pMu.Unlock()
	s.markStateDirty()
}

func (s *Service) buildStateLocked() PlayerState {
	p := s.pl
	p.EnsureLrc()
	li, sung, _, _, _, _ := p.LyricStateCached()
	st := p.State()
	ps := PlayerState{
		Index:        p.Index,
		Playing:      st.Playing,
		Streaming:    st.Streaming,
		StreamOpened: st.StreamOpened,
		Waiting:      st.Waiting,
		Position:     p.Position(),
		Duration:     p.Duration(),
		Ratio:        p.Ratio(),
		Volume:       int(st.Volume*100 + 0.5),
		Muted:        st.Muted,
		LoopMode:     st.LoopMode,
		BufRatio:     p.BufRatio(),
		Name:         p.CurrentName(),
		Err:          st.Err,
		LyricIndex:   li,
		LyricSung:    sung,
		Queue:        append([]string{}, p.QName...),
		Locals:       append([]string{}, p.QLocal...),
	}
	if ps.Index >= 0 && ps.Index < len(p.QName) {
		ps.Name = p.QName[ps.Index]
	}
	s.mu.Lock()
	ps.QueueLocalOnly = len(ps.Queue) > 0 && len(s.playRows) == 0
	s.mu.Unlock()
	return ps
}

// GetPlayerState returns the current player snapshot.
func (s *Service) GetPlayerState() PlayerState {
	s.pMu.Lock()
	defer s.pMu.Unlock()
	return s.buildStateLocked()
}

func playerStructSig(p *player.Player) string {
	st := p.State()
	return fmt.Sprintf("%d|%t|%t|%t|%t|%d|%t|%d|%s|%d|%d|%t",
		p.Index, st.Playing, st.Streaming, st.StreamOpened, st.Waiting,
		st.LoopMode, st.Muted, int(st.Volume*100+0.5), st.Err,
		len(p.QName), st.EndedCount, p.StreamDone)
}

func (s *Service) markStateDirty() {
	s.stateEmitMu.Lock()
	s.stateDirty = true
	s.stateEmitMu.Unlock()
}

func (s *Service) resetLyricsKey() {
	s.stateEmitMu.Lock()
	s.lastLyricsKey = ""
	s.stateEmitMu.Unlock()
}

func (s *Service) emitPlayerStateNow() {
	s.stateEmitMu.Lock()
	defer s.stateEmitMu.Unlock()
	s.pMu.Lock()
	ps := s.buildStateLocked()
	s.lastStateSig = playerStructSig(s.pl)
	s.stateDirty = false
	key, ly := s.buildLyricsLocked()
	s.pMu.Unlock()
	s.emit("player:state", ps)
	if key != s.lastLyricsKey {
		s.lastLyricsKey = key
		s.emit("player:lyrics", ly)
	}
}

// buildLyricsLocked builds a lyrics event; pMu must be held and the lyric file
// must already be ensured (EnsureLrc) by the caller.
func (s *Service) buildLyricsLocked() (string, PlayerLyrics) {
	p := s.pl
	key := fmt.Sprintf("%d|%s|%s|%d|%d|%t", p.Index, p.LrcFor, p.CurrentName(),
		len(p.Lrc.Secs), len(p.Lrc.WtLine), p.Lrc.Untimed)
	lines := p.Lrc.Texts
	if len(lines) == 0 {
		lines = []string{"（这首没有歌词 —— 下载时勾上「同时下载歌词」就能带上）"}
	}
	ly := PlayerLyrics{
		Index:   p.Index,
		Title:   p.CurrentName(),
		Lines:   append([]string{}, lines...),
		Secs:    append([]float64{}, p.Lrc.Secs...),
		WtLine:  append([]int{}, p.Lrc.WtLine...),
		WtSec:   append([]float64{}, p.Lrc.WtSec...),
		WtEnd:   append([]float64{}, p.Lrc.WtEnd...),
		Untimed: p.Lrc.Untimed,
		Shift:   p.LrcShift,
		Mode:    model.LyricMode(),
		LrcPath: p.LrcFor,
	}
	return key, ly
}

// emitPlayerTick runs once per 120ms tick: full player:state only on
// structural changes, lightweight player:progress while active, and lyrics
// only when the lyric file key changed (checked on change or ~1s interval).
func (s *Service) emitPlayerTick() {
	s.stateEmitMu.Lock()
	defer s.stateEmitMu.Unlock()
	s.pMu.Lock()
	p := s.pl
	sig := playerStructSig(p)
	structural := sig != s.lastStateSig || s.stateDirty
	active := p.Playing || p.Waiting || p.Streaming
	s.lyricTick++
	needLyric := structural || (active && s.lyricTick >= 8)
	var full *PlayerState
	var prog *PlayerProgress
	var lyricKey string
	var lyricEv *PlayerLyrics
	if structural {
		ps := s.buildStateLocked()
		full = &ps
		s.lastStateSig = sig
		s.stateDirty = false
		s.lyricTick = 0
		key, ly := s.buildLyricsLocked()
		lyricKey, lyricEv = key, &ly
	} else if active {
		if needLyric {
			p.EnsureLrc()
			s.lyricTick = 0
			key, ly := s.buildLyricsLocked()
			lyricKey, lyricEv = key, &ly
		}
		st := p.State()
		li, sung, _, _, _, _ := p.LyricStateCached()
		prog = &PlayerProgress{
			Index:        p.Index,
			Playing:      st.Playing,
			Streaming:    st.Streaming,
			StreamOpened: st.StreamOpened,
			Waiting:      st.Waiting,
			Position:     p.Position(),
			Duration:     p.Duration(),
			Ratio:        p.Ratio(),
			BufRatio:     p.BufRatio(),
			LyricIndex:   li,
			LyricSung:    sung,
			Err:          st.Err,
		}
	}
	s.pMu.Unlock()
	if full != nil {
		s.emit("player:state", *full)
	}
	if lyricEv != nil && lyricKey != s.lastLyricsKey {
		s.lastLyricsKey = lyricKey
		s.emit("player:lyrics", *lyricEv)
	}
	if prog != nil {
		s.emit("player:progress", *prog)
	}
}

// ==================== system ====================

// Reveal reveals a file in the system file manager.
func (s *Service) Reveal(path string) bool {
	if path == "" {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer", "/select,", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	return cmd.Start() == nil
}

// OpenFolder opens a directory in the system file manager.
func (s *Service) OpenFolder(path string) bool {
	if path == "" {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("explorer", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start() == nil
}

// OpenURL opens a URL in the default browser.
func (s *Service) OpenURL(url string) bool {
	if url == "" {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start() == nil
}

// Shutdown stops background work and closes the audio backend.
func (s *Service) Shutdown() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	s.CancelSearch()
	s.CancelDownloads()
	s.flushHistoryNow()
	s.streamMu.Lock()
	if s.streamCancel != nil {
		s.streamCancel()
		s.streamCancel = nil
	}
	s.streamMu.Unlock()
	s.pMu.Lock()
	if s.pl != nil {
		s.pl.Close()
	}
	s.pMu.Unlock()
}

// ==================== local files / lyrics ====================

func isPlayableExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp3", ".flac", ".wav", ".ogg":
		return true
	}
	return false
}

func isAudioExt(ext string) bool {
	if isPlayableExt(ext) {
		return true
	}
	switch strings.ToLower(ext) {
	case ".m4a", ".ape":
		return true
	}
	return false
}

func buildLocalFile(dir, name string, size int64, modUnix int64) LocalFile {
	ext := strings.ToLower(filepath.Ext(name))
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	title := lyric.SplitTitle(name)
	artist := lyric.SplitArtist(name)
	if title == "" {
		title = lyric.StripExt(name)
	}
	hasLrc := false
	for _, lext := range []string{".lrc", ".lrcx"} {
		if st, err := os.Stat(filepath.Join(dir, stem+lext)); err == nil && !st.IsDir() {
			hasLrc = true
		}
	}
	return LocalFile{
		Name:     name,
		Path:     filepath.Join(dir, name),
		Title:    title,
		Artist:   artist,
		Ext:      strings.TrimPrefix(ext, "."),
		Playable: isPlayableExt(ext),
		Size:     size,
		ModTime:  modUnix,
		HasLyric: hasLrc,
	}
}

// ListLocalFiles lists downloaded audio files in dir (defaults to OutDir).
func (s *Service) ListLocalFiles(dir string) []LocalFile {
	out := []LocalFile{}
	if strings.TrimSpace(dir) == "" {
		dir = s.OutDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "@") || strings.HasPrefix(name, ".") {
			continue
		}
		if !isAudioExt(filepath.Ext(name)) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, buildLocalFile(dir, name, info.Size(), info.ModTime().Unix()))
	}
	return out
}

// ScanLocalDir recursively scans dir for playable audio files
// (mp3 / flac / wav / ogg). Hidden files/directories and unfinished "@" files
// are skipped.
func (s *Service) ScanLocalDir(dir string, recursive bool) ([]LocalFile, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("目录不能为空")
	}
	root := filepath.Clean(dir)
	st, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("无法读取目录：%w", err)
	}
	if !st.IsDir() {
		return nil, errors.New("不是目录：" + root)
	}
	out := []LocalFile{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if !recursive {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, "@") {
			return nil
		}
		if !isPlayableExt(filepath.Ext(name)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, buildLocalFile(filepath.Dir(path), name, info.Size(), info.ModTime().Unix()))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// DeleteLocalFile deletes an audio file together with its sidecar lyrics.
func (s *Service) DeleteLocalFile(path string) bool {
	if path == "" {
		return false
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for _, lext := range []string{".lrc", ".lrcx"} {
		_ = os.Remove(stem + lext)
	}
	return os.Remove(path) == nil
}

// MigrateTaggedLRC splits old .lrc files with karaoke tags into clean .lrc + .lrcx.
func (s *Service) MigrateTaggedLRC(dir string) int {
	if strings.TrimSpace(dir) == "" {
		dir = s.OutDir()
	}
	return download.MigrateTaggedLRC(dir)
}

// FindLocalPath returns the local path for a search row if it is already downloaded.
func (s *Service) FindLocalPath(row model.SongRow, outDir string) string {
	s.mu.Lock()
	if strings.TrimSpace(outDir) == "" {
		outDir = s.outDirLocked()
	}
	cacheDir := s.streamDirLocked()
	s.mu.Unlock()
	if p := download.FindLocal(row, outDir); p != "" {
		return p
	}
	return download.FindLocal(row, cacheDir)
}

// PlayLocalFiles plays a list of local file paths starting at index.
func (s *Service) PlayLocalFiles(paths []string, index int) bool {
	if index < 0 || index >= len(paths) {
		return false
	}
	names := make([]string, len(paths))
	tags := make([]string, len(paths))
	for i, p := range paths {
		base := filepath.Base(p)
		title := lyric.SplitTitle(base)
		artist := lyric.SplitArtist(base)
		if title == "" {
			title = lyric.StripExt(base)
		}
		if artist != "" {
			names[i] = title + " - " + artist
		} else {
			names[i] = title
		}
		tags[i] = model.SanitizeFilename(lyric.StripExt(base))
	}
	locals := append([]string(nil), paths...)
	s.mu.Lock()
	s.playRows = nil
	outDir := s.outDirLocked()
	s.mu.Unlock()
	s.pMu.Lock()
	s.pl.SetQueue(names, locals, tags, outDir)
	ok := s.pl.PlayAt(index)
	s.pMu.Unlock()
	if ok {
		s.status("播放：" + names[index])
	} else {
		s.status("打不开这首音频（文件坏了？或本机没有可用的音频设备）")
	}
	s.resetLyricsKey()
	s.emitPlayerStateNow()
	return ok
}

// DownloadCurrentLyric downloads only the lyrics for the currently playing track.
func (s *Service) DownloadCurrentLyric() bool {
	s.mu.Lock()
	rows := append([]model.SongRow(nil), s.playRows...)
	outDir := s.outDirLocked()
	s.mu.Unlock()
	s.pMu.Lock()
	idx := s.pl.Index
	local := ""
	if idx >= 0 {
		local = s.pl.LocalAt(idx)
	}
	s.pMu.Unlock()
	if idx < 0 || idx >= len(rows) {
		s.status("没有正在播放的歌曲")
		return false
	}
	if local != "" {
		outDir = filepath.Dir(local)
	}
	if _, err := s.StartDownloadLyricOnly([]model.SongRow{rows[idx]}, outDir); err != nil {
		s.status("下载歌词失败：" + err.Error())
		return false
	}
	s.status("开始下载歌词：" + rows[idx].Name)
	return true
}
