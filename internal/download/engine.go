package download

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/kugou"
	"github.com/lichenxin/lemusic/internal/source/kuwo"
	"github.com/lichenxin/lemusic/internal/source/netease"
	"github.com/lichenxin/lemusic/internal/source/qq"
	"github.com/lichenxin/lemusic/internal/source/yinyueku"
)

// ChunkSize is the Range chunk size in bytes (1 MB).
const ChunkSize = 1048576

// MaxRetry is the maximum number of retries for a single chunk request.
const MaxRetry = 3

// DefaultWorkers is the factory default parallel download worker count.
const DefaultWorkers = 4

// ProbeThreads is the default number of parallel probe workers.
const ProbeThreads = 12

// SourceInfo describes one registered music source.
type SourceInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Desc    string `json:"desc"`
}

// Sources returns the source registry in display order.
func Sources() []SourceInfo {
	return []SourceInfo{
		{ID: "kuwo", Name: "酷我", Enabled: true, Desc: "官方 mobi.s 取链（DES 加密）+ 第三方兜底"},
		{ID: "netease", Name: "网易云", Enabled: true, Desc: "weapi（AES×2 + RSA）；未登录只有 320k mp3，付费曲无直链"},
		{ID: "kugou", Name: "酷狗", Enabled: true, Desc: "移动端搜索 + CDN 取链（免签名）；免费曲能给 flac，付费曲无直链"},
		{ID: "qq", Name: "QQ音乐", Enabled: true, Desc: "官方 musicu.fcg（需设备指纹 QIMEI36）；免费曲能给 flac，付费曲无直链"},
		{ID: "migu", Name: "咪咕", Enabled: false, Desc: "待移植"},
		{ID: "yinyueku", Name: "音乐库", Enabled: true, Desc: "聚合站 api.php（免登录免签名）；代价：列表体积要逐首取直链探出来"},
	}
}

// SourceName returns the display name of a source id, or id itself if unknown.
func SourceName(id string) string {
	for _, s := range Sources() {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

// Workers returns how many download workers to start for jobCount jobs.
// maxWorkers <= 0 falls back to DefaultWorkers; jobCount < 1 still gives 1.
func Workers(jobCount, maxWorkers int) int {
	maxw := maxWorkers
	if maxw < 1 {
		maxw = DefaultWorkers
	}
	if jobCount < 1 {
		return 1
	}
	if jobCount > maxw {
		return maxw
	}
	return jobCount
}

// Mine reports whether shard owns job idx. Sharding is modulo-based so that
// long and short jobs interleave across workers.
func Mine(idx, shard, nshards int) bool {
	if nshards < 1 {
		nshards = 1
	}
	if idx < 0 {
		return false
	}
	return idx%nshards == shard
}

// Event is the progress/status event replacing the original 5-segment string
// messages. Kind is one of: search, serror, resolve, start, progress, done,
// fail, cancelled, fatal, lyric.
type Event struct {
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"`
	Job    int    `json:"job"`
	Bytes  int    `json:"bytes,omitempty"`
	Total  int    `json:"total,omitempty"`
	Path   string `json:"path,omitempty"`
	Err    string `json:"err,omitempty"`
	Count  int    `json:"count,omitempty"`
	Hidden int    `json:"hidden,omitempty"`
}

// EventFunc receives engine events. A nil callback is ignored.
type EventFunc func(Event)

func emit(onEvent EventFunc, ev Event) {
	if onEvent != nil {
		onEvent(ev)
	}
}

// SourceHeaders returns the User-Agent and extra headers required by src.
func SourceHeaders(src string) (string, map[string]string) {
	switch src {
	case "netease":
		return netease.UserAgent(), netease.Headers()
	case "kugou":
		return kugou.UserAgent(), kugou.Headers()
	case "qq":
		return qq.UserAgent(), qq.Headers()
	case "yinyueku":
		return yinyueku.UserAgent(), yinyueku.Headers()
	default:
		return kuwo.UserAgent(), kuwo.Headers()
	}
}

// PrepareFor resets req headers to the set required by src, mirroring the
// original preparefor helper.
func PrepareFor(req *http.Request, src string) {
	if req == nil {
		return
	}
	ua, headers := SourceHeaders(src)
	for k := range req.Header {
		delete(req.Header, k)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", ua)
}

// DirectURL resolves a playable direct link for src/songID; empty on failure.
func DirectURL(ctx context.Context, src, songID string) (link string) {
	if ctx == nil {
		ctx = context.Background()
	}
	defer func() {
		if recover() != nil {
			link = ""
		}
	}()
	switch src {
	case "netease":
		if v, err := netease.DirectURL(ctx, songID); err == nil {
			return v
		}
	case "kugou":
		if v, err := kugou.DirectURL(ctx, songID); err == nil {
			return v
		}
	case "qq":
		if v, err := qq.DirectURL(ctx, songID); err == nil {
			return v
		}
	case "yinyueku":
		if v, err := yinyueku.DirectURL(ctx, songID); err == nil {
			return v
		}
	default:
		if v, err := kuwo.DirectURL(ctx, songID); err == nil {
			return v
		}
	}
	return ""
}

// SearchSource runs phase A (one source's official search) and emits
// search/serror events. Rows are returned unfiltered.
func SearchSource(ctx context.Context, src, keyword string, limit int, onEvent EventFunc) []model.SongRow {
	if ctx == nil {
		ctx = context.Background()
	}
	var rows []model.SongRow
	switch src {
	case "kuwo":
		got, err := kuwo.Search(ctx, keyword, limit)
		if err != nil {
			emit(onEvent, Event{Kind: "serror", Source: src, Err: ErrMsg(err)})
		}
		rows = got
	case "netease":
		got, err := netease.Search(ctx, keyword, limit)
		if err != nil {
			emit(onEvent, Event{Kind: "serror", Source: src, Err: ErrMsg(err)})
		}
		rows = got
	case "kugou":
		got, err := kugou.Search(ctx, keyword, limit)
		if err != nil {
			emit(onEvent, Event{Kind: "serror", Source: src, Err: ErrMsg(err)})
		}
		rows = got
	case "qq":
		got, err := qq.Search(ctx, keyword, limit)
		if err != nil {
			emit(onEvent, Event{Kind: "serror", Source: src, Err: ErrMsg(err)})
		}
		rows = got
	case "yinyueku":
		got, err := yinyueku.Search(ctx, keyword, limit)
		if err != nil {
			emit(onEvent, Event{Kind: "serror", Source: src, Err: ErrMsg(err)})
		}
		rows = got
	default:
		return []model.SongRow{}
	}
	if rows == nil {
		rows = []model.SongRow{}
	}
	emit(onEvent, Event{Kind: "search", Source: src, Count: len(rows), Hidden: 0})
	return rows
}

// ProbeRows fills third-party direct links/sizes into rows in place using up
// to maxThreads workers and an optional total time budget. Rows that already
// have size are skipped; kuwo rows have no third-party probe path.
func ProbeRows(ctx context.Context, rows []model.SongRow, budget time.Duration, maxThreads int) []model.SongRow {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(rows) == 0 {
		return rows
	}
	if maxThreads < 1 {
		maxThreads = 1
	}
	var deadline time.Time
	if budget > 0 {
		deadline = time.Now().Add(budget)
	}
	workers := maxThreads
	if workers > len(rows) {
		workers = len(rows)
	}
	var next atomic.Int64
	next.Store(-1)
	done := make(chan struct{})
	for w := 0; w < workers; w++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for {
				if ctx.Err() != nil {
					return
				}
				if !deadline.IsZero() && time.Now().After(deadline) {
					return
				}
				i := int(next.Add(1))
				if i >= len(rows) {
					return
				}
				probeRowAt(ctx, rows, i)
			}
		}()
	}
	for w := 0; w < workers; w++ {
		<-done
	}
	return rows
}

func probeRowAt(ctx context.Context, rows []model.SongRow, i int) {
	if HasSize(rows[i]) {
		return
	}
	src := SrcID(rows[i])
	switch src {
	case "netease", "qq", "kugou", "yinyueku":
	default:
		return
	}
	rctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	switch src {
	case "netease":
		netease.ProbeRow(rctx, &rows[i])
	case "qq":
		qq.ProbeRow(rctx, &rows[i])
	case "kugou":
		kugou.ProbeRow(rctx, &rows[i])
	case "yinyueku":
		yinyueku.ProbeRow(rctx, &rows[i])
	}
}

// SliceRows splits rows into k round-robin slices: part j keeps indices
// j, j+k, j+2k... k is clamped into [1, len(rows)]; an empty input yields
// zero parts.
func SliceRows(rows []model.SongRow, k int) [][]model.SongRow {
	parts := [][]model.SongRow{}
	total := len(rows)
	if k < 1 {
		k = 1
	}
	if k > total {
		k = total
	}
	for j := 0; j < k; j++ {
		part := []model.SongRow{}
		for t := j; t < total; t += k {
			part = append(part, rows[t])
		}
		parts = append(parts, part)
	}
	return parts
}

// SearchEntry runs the two-phase search serially: each source's official
// search, then probing with a 15s budget, then the downloadable filter.
func SearchEntry(ctx context.Context, srcIDs []string, keyword string, limit int, onEvent EventFunc) []model.SongRow {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(srcIDs) == 0 {
		return []model.SongRow{}
	}
	var mu sync.Mutex
	rows := []model.SongRow{}
	var wg sync.WaitGroup
	for _, src := range srcIDs {
		wg.Add(1)
		go func(src string) {
			defer wg.Done()
			one := SearchSource(ctx, src, keyword, limit, onEvent)
			mu.Lock()
			rows = append(rows, one...)
			mu.Unlock()
		}(src)
	}
	wg.Wait()
	rows = ProbeRows(ctx, rows, 15*time.Second, ProbeThreads)
	return KeepDownloadable(rows)
}

// TrialClip reports whether a row's declared duration and byte size indicate
// a short preview clip rather than the full song.
func TrialClip(row model.SongRow) bool {
	d := atoiLoose(row.Duration)
	b := row.Bytes
	if d < 60 || b <= 0 {
		return false
	}
	minbps := 5500
	switch row.Ext {
	case "flac", "wav", "ape":
		minbps = 20000
	}
	return b < d*minbps
}

// KeepDownloadable keeps only rows that have a usable size and are not trial clips.
func KeepDownloadable(rows []model.SongRow) []model.SongRow {
	out := []model.SongRow{}
	for _, r := range rows {
		if HasSize(r) && !TrialClip(r) {
			out = append(out, r)
		}
	}
	return out
}

// FormatDuration formats seconds as "4:29"; non-positive -> "-:-".
func FormatDuration(secs int) string {
	return kuwo.FormatDuration(secs)
}

// SetNameOrder sets the filename order: "name_artist" or "artist_name".
func SetNameOrder(v string) {
	model.SetNameOrder(v)
}

// NameOrder returns the current filename order.
func NameOrder() string {
	return model.NameOrder()
}

// SetLyricMode sets the lyric mode: "both", "orig" or "trans".
func SetLyricMode(v string) {
	model.SetLyricMode(v)
}

// LyricMode returns the current lyric mode.
func LyricMode() string {
	return model.LyricMode()
}

// NameBase returns the unsanitized base name in the current order.
func NameBase(name, artist string) string {
	return model.NameBase(name, artist)
}

// LabelBase converts a history label ("歌名 - 歌手") into a sanitized base
// name in the requested order.
func LabelBase(label, order string) string {
	return model.LabelBase(label, order)
}

// SongLabel returns the summary label "歌名 - 歌手", or "" when the wire row
// lacks the artist field entirely.
func SongLabel(row []string) string {
	return model.SongLabel(row)
}

// BaseOf returns the sanitized base filename for a wire row, or "" when the
// row lacks the artist field entirely.
func BaseOf(row []string) string {
	return model.BaseOf(row)
}

// SongBytes returns the row's expected byte count (display size may be 0/low).
func SongBytes(row model.SongRow) int {
	return row.Bytes
}

// SrcID returns the row's source id, defaulting to "kuwo" for old rows.
func SrcID(row model.SongRow) string {
	if row.Src == "" {
		return "kuwo"
	}
	return row.Src
}

// SongURL returns the direct link carried by the row (empty means resolve later).
func SongURL(row model.SongRow) string {
	return row.URL
}

// HasSize reports whether the row has a usable size (size text non-empty and bytes > 0).
func HasSize(row model.SongRow) bool {
	if row.SizeText == "" {
		return false
	}
	return row.Bytes > 0
}

func baseOfSong(row model.SongRow) string {
	return model.SanitizeFilename(NameBase(row.Name, row.Artist))
}

func jobSrc(row model.SongRow) string {
	if row.Src == "" {
		return "kuwo"
	}
	return row.Src
}
