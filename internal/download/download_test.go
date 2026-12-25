package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
)

func TestWorkers(t *testing.T) {
	cases := []struct {
		jobCount   int
		maxWorkers int
		want       int
	}{
		{2, 4, 2},
		{10, 4, 4},
		{10, 0, DefaultWorkers},
		{10, -1, DefaultWorkers},
		{0, 8, 1},
		{0, 0, 1},
		{5, 1, 1},
	}
	for _, c := range cases {
		if got := Workers(c.jobCount, c.maxWorkers); got != c.want {
			t.Errorf("Workers(%d, %d) = %d, want %d", c.jobCount, c.maxWorkers, got, c.want)
		}
	}
}

func TestMineAndStepPartition(t *testing.T) {
	bad := 0
	for ns := 1; ns <= 5; ns++ {
		nj := 11
		seen := make([]int, nj)
		for sh := 0; sh < ns; sh++ {
			for i := sh; i < nj; i += ns {
				seen[i]++
			}
		}
		for _, v := range seen {
			if v != 1 {
				bad++
			}
		}
		for sh := 0; sh < ns; sh++ {
			for i := 0; i < nj; i++ {
				if Mine(i, sh, ns) != ((i % ns) == sh) {
					bad++
				}
			}
		}
	}
	if bad != 0 {
		t.Fatalf("partition/mine mismatch count = %d", bad)
	}
	if Mine(-1, 0, 4) {
		t.Error("Mine(-1) should be false")
	}
	if !Mine(0, 0, 0) || !Mine(1, 0, 0) || Mine(1, 1, 0) {
		t.Error("Mine with nshards<1 should clamp to 1 and keep shard 0 only")
	}
}

func makeRows(n int) []model.SongRow {
	rows := make([]model.SongRow, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, model.SongRow{
			ID:       "s" + strconv.Itoa(i),
			Name:     "歌" + strconv.Itoa(i),
			Artist:   "手",
			Album:    "辑",
			Duration: "60",
			Ext:      "flac",
			SizeText: "1 MB",
			Bytes:    1,
			Src:      "kuwo",
		})
	}
	return rows
}

func TestSliceRows(t *testing.T) {
	rows := makeRows(11)
	for k := 1; k <= 5; k++ {
		parts := SliceRows(rows, k)
		if len(parts) != k {
			t.Fatalf("SliceRows(k=%d) len = %d", k, len(parts))
		}
		minn := 11
		maxn := 0
		tot := 0
		seen := map[string]int{}
		for _, p := range parts {
			if len(p) < minn {
				minn = len(p)
			}
			if len(p) > maxn {
				maxn = len(p)
			}
			tot += len(p)
			for _, r := range p {
				seen[r.ID]++
			}
		}
		if tot != 11 {
			t.Errorf("k=%d total rows = %d, want 11", k, tot)
		}
		if maxn-minn > 1 {
			t.Errorf("k=%d imbalance min=%d max=%d", k, minn, maxn)
		}
		for id, c := range seen {
			if c != 1 {
				t.Errorf("k=%d row %s seen %d times", k, id, c)
			}
		}
		for sj := 0; sj < len(parts) && sj < 11; sj++ {
			if len(parts[sj]) == 0 || parts[sj][0].ID != "s"+strconv.Itoa(sj) {
				t.Errorf("k=%d part %d first row not round-robin", k, sj)
			}
		}
	}
	if got := len(SliceRows(rows, 0)); got != 1 {
		t.Errorf("SliceRows(k=0) len = %d, want 1", got)
	}
	if got := len(SliceRows(rows, 20)); got != 11 {
		t.Errorf("SliceRows(k=20) len = %d, want 11", got)
	}
	if got := len(SliceRows([]model.SongRow{}, 4)); got != 0 {
		t.Errorf("SliceRows(empty) len = %d, want 0", got)
	}
}

func trialRow(dur, ext string, sizeBytes int) model.SongRow {
	return model.SongRow{
		ID:       "1",
		Name:     "歌",
		Artist:   "手",
		Album:    "专辑",
		Duration: dur,
		Ext:      ext,
		SizeText: "有大小",
		Bytes:    sizeBytes,
		Src:      "kuwo",
	}
}

func TestTrialClipAndKeepDownloadable(t *testing.T) {
	cases := []struct {
		name  string
		row   model.SongRow
		trial bool
	}{
		{"正常 mp3（240s / 4MB）不是试听", trialRow("240", "mp3", 4000000), false},
		{"30 秒 mp3 片段（240s / 480KB）判为试听", trialRow("240", "mp3", 480000), true},
		{"30 秒高码率片段（300s / 1.2MB）判为试听", trialRow("300", "mp3", 1200000), true},
		{"真·短歌（40s / 500KB）不判", trialRow("40", "mp3", 500000), false},
		{"时长未知（0）不判", trialRow("0", "mp3", 300000), false},
		{"正常 flac（240s / 30MB）不是试听", trialRow("240", "flac", 30000000), false},
		{"flac 试听片段（240s / 1.9MB）判为试听", trialRow("240", "flac", 1900000), true},
		{"flac 边界以下判为试听", trialRow("240", "flac", 4799999), true},
		{"flac 边界值不算试听", trialRow("240", "flac", 4800000), false},
		{"wav 走无损阈值", trialRow("100", "wav", 1999999), true},
		{"ape 走无损阈值", trialRow("100", "ape", 2000000), false},
	}
	for _, c := range cases {
		if got := TrialClip(c.row); got != c.trial {
			t.Errorf("%s: TrialClip = %v, want %v", c.name, got, c.trial)
		}
	}
	rows := []model.SongRow{
		trialRow("240", "mp3", 4000000),
		trialRow("240", "mp3", 480000),
		trialRow("180", "flac", 20000000),
		{ID: "nosize", Name: "无大小无直链", Artist: "手", Duration: "240", SizeText: "", Ext: "", Bytes: 0},
		{ID: "urlonly", Name: "无大小有直链", Artist: "手", Duration: "0", SizeText: "", Ext: "", Bytes: 0, URL: "http://x/a.mp3"},
	}
	kept := KeepDownloadable(rows)
	if len(kept) != 2 {
		t.Fatalf("KeepDownloadable len = %d, want 2: %+v", len(kept), kept)
	}
	if kept[0].Bytes != 4000000 || kept[1].Bytes != 20000000 {
		t.Fatalf("KeepDownloadable kept wrong rows: %+v", kept)
	}
}

func TestMergeOrdered(t *testing.T) {
	parts := [][]model.SongRow{
		{{ID: "a1"}, {ID: "a2"}},
		{},
		{{ID: "c1"}},
	}
	got := mergeOrdered(parts)
	if len(got) != 3 || got[0].ID != "a1" || got[1].ID != "a2" || got[2].ID != "c1" {
		t.Fatalf("mergeOrdered = %+v", got)
	}
}

func streamRow(name string) model.SongRow {
	return model.SongRow{ID: name, Name: name, Artist: "手", Duration: "200", Ext: "mp3", SizeText: "2.00 MB", Bytes: 2 * 1024 * 1024, Src: "kuwo"}
}

func TestSearchEntryStreamOrderAndTimeout(t *testing.T) {
	old := searchSourceFn
	defer func() { searchSourceFn = old }()
	searchSourceFn = func(ctx context.Context, src, keyword string, limit int, onEvent EventFunc) []model.SongRow {
		switch src {
		case "a":
			select {
			case <-time.After(30 * time.Millisecond):
			case <-ctx.Done():
				return nil
			}
			return []model.SongRow{streamRow("A")}
		case "b":
			select {
			case <-time.After(5 * time.Millisecond):
			case <-ctx.Done():
				return nil
			}
			return []model.SongRow{streamRow("B")}
		case "slow":
			<-ctx.Done()
			return nil
		}
		return nil
	}

	type got struct {
		hits     int
		hidden   int
		rows     []model.SongRow
		timedOut bool
	}
	var mu sync.Mutex
	order := []string{}
	results := map[string]got{}
	rows := SearchEntryStream(context.Background(), []string{"a", "b", "slow"}, "k", 10, 200*time.Millisecond, 4, nil,
		func(idx int, src string, part []model.SongRow, hits, hidden int, timedOut bool, dur time.Duration) {
			mu.Lock()
			order = append(order, src)
			results[src] = got{hits: hits, hidden: hidden, rows: part, timedOut: timedOut}
			mu.Unlock()
		})
	if len(rows) != 2 || rows[0].ID != "A" || rows[1].ID != "B" {
		t.Fatalf("ordered rows = %+v", rows)
	}
	if len(order) != 3 || order[0] != "b" || order[2] != "slow" {
		t.Fatalf("completion order = %v, want b first and slow last", order)
	}
	if results["a"].hits != 1 || len(results["a"].rows) != 1 || results["a"].timedOut {
		t.Fatalf("a result = %+v", results["a"])
	}
	if results["b"].hits != 1 || len(results["b"].rows) != 1 || results["b"].timedOut {
		t.Fatalf("b result = %+v", results["b"])
	}
	if results["slow"].hits != 0 || !results["slow"].timedOut {
		t.Fatalf("slow result = %+v", results["slow"])
	}
}

func TestMigrateTaggedLRC(t *testing.T) {
	dir := t.TempDir()
	lx := "[00:01.00]<100,100>原<200,100>文\r\n[00:01.00]<0,0>译<0,0>文\r\n"
	a := filepath.Join(dir, "a.lrc")
	if err := os.WriteFile(a, []byte(lx), 0644); err != nil {
		t.Fatal(err)
	}
	clean := "[00:01.00]干净\r\n"
	b := filepath.Join(dir, "b.lrc")
	if err := os.WriteFile(b, []byte(clean), 0644); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(dir, "c.lrc")
	if err := os.WriteFile(c, []byte(lx), 0644); err != nil {
		t.Fatal(err)
	}
	cSide := filepath.Join(dir, "c.lrcx")
	if err := os.WriteFile(cSide, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}

	n := MigrateTaggedLRC(dir)
	if n != 2 {
		t.Fatalf("MigrateTaggedLRC = %d, want 2", n)
	}
	aData, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(aData, []byte("<")) || !bytes.Contains(aData, []byte("原")) {
		t.Errorf("migrated .lrc not clean: %q", aData)
	}
	aSide, err := os.ReadFile(filepath.Join(dir, "a.lrcx"))
	if err != nil {
		t.Fatal(err)
	}
	if string(aSide) != lx {
		t.Errorf("a.lrcx = %q, want original tagged text", aSide)
	}
	bData, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(bData) != clean {
		t.Errorf("clean .lrc was modified: %q", bData)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.lrcx")); !os.IsNotExist(err) {
		t.Errorf("clean .lrc should not create a sidecar")
	}
	cSideData, err := os.ReadFile(cSide)
	if err != nil {
		t.Fatal(err)
	}
	if string(cSideData) != "keep" {
		t.Errorf("existing sidecar overwritten: %q", cSideData)
	}
	if got := MigrateTaggedLRC(""); got != 0 {
		t.Errorf("MigrateTaggedLRC(empty) = %d, want 0", got)
	}
}

func patternBody(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('0' + i%10)
	}
	return b
}

func TestDownloadOne200(t *testing.T) {
	body := patternBody(256)
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(body); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "a.mp3")
	var events []Event
	got := DownloadOne(context.Background(), srv.URL+"/a.mp3", out, nil, 7, func(e Event) {
		events = append(events, e)
	})
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d", got, len(body))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("downloaded bytes mismatch")
	}
	mu.Lock()
	gotRanges := append([]string(nil), ranges...)
	mu.Unlock()
	if len(gotRanges) != 1 || gotRanges[0] != "bytes=0-1048575" {
		t.Errorf("Range headers = %v, want [bytes=0-1048575]", gotRanges)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1: %+v", len(events), events)
	}
	e := events[0]
	if e.Kind != "progress" || e.Job != 7 || e.Bytes != len(body) || e.Total != len(body) || e.Path != out {
		t.Errorf("unexpected progress event: %+v", e)
	}
}

func TestDownloadOneNoRangeOverwrite(t *testing.T) {
	body := patternBody(300)
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "a.mp3")
	if err := os.WriteFile(out, []byte("OLDGARBAGE"), 0644); err != nil {
		t.Fatal(err)
	}
	var events []Event
	got := DownloadOne(context.Background(), srv.URL+"/a.mp3", out, nil, 0, func(e Event) {
		events = append(events, e)
	})
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d", got, len(body))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatalf("file not overwritten: got %q", data)
	}
	mu.Lock()
	firstRange := ""
	if len(ranges) > 0 {
		firstRange = ranges[0]
	}
	mu.Unlock()
	if firstRange != "bytes=10-1048585" {
		t.Errorf("first Range = %q, want bytes=10-1048585", firstRange)
	}
	if len(events) != 1 || events[0].Bytes != len(body) || events[0].Total != len(body) {
		t.Errorf("unexpected events: %+v", events)
	}
}

type rangeLog struct {
	mu     sync.Mutex
	ranges []string
}

func (l *rangeLog) add(s string) {
	l.mu.Lock()
	l.ranges = append(l.ranges, s)
	l.mu.Unlock()
}

func (l *rangeLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.ranges...)
}

func parseReqRange(h string) (start, end int, ok bool) {
	if !strings.HasPrefix(h, "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimPrefix(h, "bytes=")
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	s, err1 := strconv.Atoi(parts[0])
	e, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return s, e, true
}

func newRangeServer(body []byte, log *rangeLog) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rh := r.Header.Get("Range")
		log.add(rh)
		start, end, ok := parseReqRange(rh)
		if !ok {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		if start >= len(body) {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(body)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if end >= len(body) {
			end = len(body) - 1
		}
		chunk := body[start : end+1]
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
		w.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(chunk)
	}))
}

func TestDownloadOneRangeChunks(t *testing.T) {
	body := patternBody(2*ChunkSize + 1234)
	log := &rangeLog{}
	srv := newRangeServer(body, log)
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "chunks.mp3")
	var events []Event
	got := DownloadOne(context.Background(), srv.URL+"/chunks.mp3", out, nil, 2, func(e Event) {
		events = append(events, e)
	})
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d", got, len(body))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("multi-chunk file content mismatch")
	}
	ranges := log.list()
	if len(ranges) != 3 {
		t.Fatalf("range requests = %d, want 3: %v", len(ranges), ranges)
	}
	wantStarts := []string{
		fmt.Sprintf("bytes=0-%d", ChunkSize-1),
		fmt.Sprintf("bytes=%d-%d", ChunkSize, 2*ChunkSize-1),
		fmt.Sprintf("bytes=%d-%d", 2*ChunkSize, 3*ChunkSize-1),
	}
	for i, want := range wantStarts {
		if ranges[i] != want {
			t.Errorf("range[%d] = %q, want %q", i, ranges[i], want)
		}
	}
	if len(events) != 3 {
		t.Fatalf("progress events = %d, want 3", len(events))
	}
	for i, e := range events {
		if e.Kind != "progress" || e.Job != 2 || e.Path != out {
			t.Errorf("event[%d] unexpected: %+v", i, e)
		}
	}
	last := events[len(events)-1]
	if last.Bytes != len(body) || last.Total != len(body) {
		t.Errorf("final progress = %+v, want bytes/total %d", last, len(body))
	}
}

func TestDownloadOneRetryAfterPartialChunkDoesNotDuplicate(t *testing.T) {
	const partial = 500000
	body := patternBody(partial + 600000)
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := parseReqRange(r.Header.Get("Range"))
		if !ok {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		n := atomic.AddInt32(&attempts, 1)
		if start >= len(body) {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(body)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if end >= len(body) {
			end = len(body) - 1
		}
		chunk := body[start : end+1]
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
		w.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
		w.WriteHeader(http.StatusPartialContent)
		if n == 1 {
			_, _ = w.Write(chunk[:100000])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Errorf("server does not support hijacking")
				return
			}
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		_, _ = w.Write(chunk)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "retry.mp3")
	if err := os.WriteFile(out, body[:partial], 0644); err != nil {
		t.Fatal(err)
	}
	got := DownloadOne(context.Background(), srv.URL+"/retry.mp3", out, nil, 0, nil)
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d (attempts=%d)", got, len(body), atomic.LoadInt32(&attempts))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatalf("retried chunk duplicated/corrupted: len=%d want=%d", len(data), len(body))
	}
}

func TestDownloadEntryStreamKeepsPrefixedPath(t *testing.T) {
	body := patternBody(2048)
	log := &rangeLog{}
	srv := newRangeServer(body, log)
	defer srv.Close()
	dir := t.TempDir()
	job := model.SongRow{
		ID:       "s1",
		Name:     "歌",
		Artist:   "手",
		Duration: "60",
		Ext:      "mp3",
		SizeText: "2 KB",
		Bytes:    len(body),
		Src:      "kuwo",
		URL:      srv.URL + "/s.mp3",
	}
	var donePath string
	DownloadEntry(context.Background(), []model.SongRow{job}, dir, []string{"stream"}, nil, func(e Event) {
		if e.Kind == "done" {
			donePath = e.Path
		}
	})
	if donePath == "" || !strings.HasPrefix(filepath.Base(donePath), "@") {
		t.Fatalf("stream done path = %q, want @-prefixed path", donePath)
	}
	if _, err := os.Stat(donePath); err != nil {
		t.Fatalf("streamed file missing at @ path: %v", err)
	}
	base := strings.TrimPrefix(filepath.Base(donePath), "@")
	if _, err := os.Stat(filepath.Join(dir, base)); !os.IsNotExist(err) {
		t.Fatalf("stream mode should not finalize in download layer, found %q", base)
	}
}

func TestDownloadEntryRetriesWithFreshURL(t *testing.T) {
	body := patternBody(4096)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "expired", http.StatusForbidden)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer good.Close()

	old := resolveDirectURL
	resolveDirectURL = func(context.Context, string, string) string { return good.URL + "/fresh.mp3" }
	defer func() { resolveDirectURL = old }()

	dir := t.TempDir()
	job := model.SongRow{
		ID: "s1", Name: "歌", Artist: "手", Duration: "60", Ext: "mp3", Src: "yinyueku",
		URL: bad.URL + "/stale.mp3",
	}
	var done Event
	DownloadEntryShard(context.Background(), []model.SongRow{job}, dir, nil, 0, 1, nil, func(e Event) {
		if e.Kind == "done" {
			done = e
		}
	})
	if done.Path == "" {
		t.Fatalf("expected done event after fresh URL retry, got %+v", done)
	}
	data, err := os.ReadFile(done.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatalf("downloaded bytes mismatch after fresh URL retry")
	}
}

func TestFindLocalRequiresExtensionBoundary(t *testing.T) {
	row := model.SongRow{Name: "晴天", Artist: "周杰伦"}
	base := baseOfSong(row)

	dir := t.TempDir()
	exact := filepath.Join(dir, base+".mp3")
	longer := filepath.Join(dir, base+" (Live).mp3")
	if err := os.WriteFile(longer, []byte("live"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exact, []byte("exact"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := FindLocal(row, dir); got != exact {
		t.Errorf("FindLocal = %q, want exact %q", got, exact)
	}
	if got := ResolveLocals([]model.SongRow{row}, dir)[0]; got != exact {
		t.Errorf("ResolveLocals = %q, want exact %q", got, exact)
	}

	onlyLonger := t.TempDir()
	if err := os.WriteFile(filepath.Join(onlyLonger, base+" (Live).mp3"), []byte("live"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := FindLocal(row, onlyLonger); got != "" {
		t.Errorf("FindLocal matched longer prefix file %q", got)
	}
	if got := ResolveLocals([]model.SongRow{row}, onlyLonger)[0]; got != "" {
		t.Errorf("ResolveLocals matched longer prefix file %q", got)
	}

	dirOnly := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirOnly, base+".mp3"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := FindLocal(row, dirOnly); got != "" {
		t.Errorf("FindLocal matched directory %q", got)
	}
	if got := ResolveLocals([]model.SongRow{row}, dirOnly)[0]; got != "" {
		t.Errorf("ResolveLocals matched directory %q", got)
	}
}

func TestDownloadOneResume(t *testing.T) {
	body := patternBody(2*ChunkSize + 100)
	partial := 500000
	log := &rangeLog{}
	srv := newRangeServer(body, log)
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "resume.mp3")
	if err := os.WriteFile(out, body[:partial], 0644); err != nil {
		t.Fatal(err)
	}
	var events []Event
	got := DownloadOne(context.Background(), srv.URL+"/resume.mp3", out, nil, 0, func(e Event) {
		events = append(events, e)
	})
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d", got, len(body))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("resumed file content mismatch")
	}
	ranges := log.list()
	if len(ranges) == 0 {
		t.Fatal("no range request recorded")
	}
	wantFirst := fmt.Sprintf("bytes=%d-%d", partial, partial+ChunkSize-1)
	if ranges[0] != wantFirst {
		t.Errorf("first range = %q, want %q", ranges[0], wantFirst)
	}
	if len(events) == 0 {
		t.Fatal("expected progress events")
	}
	last := events[len(events)-1]
	if last.Bytes != len(body) || last.Total != len(body) {
		t.Errorf("final progress = %+v, want bytes/total %d", last, len(body))
	}
}

func TestDownloadOne416(t *testing.T) {
	t.Run("non-empty local file means complete", func(t *testing.T) {
		body := patternBody(500)
		var hits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&hits, 1)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(body)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer srv.Close()

		out := filepath.Join(t.TempDir(), "done.mp3")
		if err := os.WriteFile(out, body, 0644); err != nil {
			t.Fatal(err)
		}
		var events []Event
		got := DownloadOne(context.Background(), srv.URL+"/done.mp3", out, nil, 0, func(e Event) {
			events = append(events, e)
		})
		if got != len(body) {
			t.Fatalf("DownloadOne with 416 = %d, want %d", got, len(body))
		}
		if atomic.LoadInt32(&hits) != 1 {
			t.Errorf("server hits = %d, want 1", hits)
		}
		if len(events) != 0 {
			t.Errorf("events = %+v, want none", events)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, body) {
			t.Fatal("existing complete file mutated")
		}
	})

	t.Run("empty local file gives up after 2 attempts", func(t *testing.T) {
		var hits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&hits, 1)
			w.Header().Set("Content-Range", "bytes */100")
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer srv.Close()

		out := filepath.Join(t.TempDir(), "empty.mp3")
		got := DownloadOne(context.Background(), srv.URL+"/empty.mp3", out, nil, 0, nil)
		if got != -1 {
			t.Fatalf("DownloadOne on persistent 416 = %d, want -1", got)
		}
		if atomic.LoadInt32(&hits) != 2 {
			t.Errorf("server hits = %d, want 2", hits)
		}
	})
}

func TestDownloadOneUnknownTotal(t *testing.T) {
	body := patternBody(100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "unknown.mp3")
	var events []Event
	got := DownloadOne(context.Background(), srv.URL+"/unknown.mp3", out, nil, 0, func(e Event) {
		events = append(events, e)
	})
	if got != len(body) {
		t.Fatalf("DownloadOne = %d, want %d", got, len(body))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("content mismatch")
	}
	if len(events) != 1 || events[0].Total != -1 || events[0].Bytes != len(body) {
		t.Errorf("unexpected event: %+v", events)
	}
}

func TestDownloadOnePauseResume(t *testing.T) {
	body := patternBody(128)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "paused.mp3")
	ctrl := make(chan string, 4)
	ctrl <- "pause"
	resCh := make(chan int, 1)
	evCh := make(chan Event, 8)
	go func() {
		resCh <- DownloadOne(context.Background(), srv.URL+"/paused.mp3", out, ctrl, 3, func(e Event) {
			evCh <- e
		})
	}()
	time.Sleep(80 * time.Millisecond)
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("request sent while paused")
	}
	if len(evCh) != 0 {
		t.Fatal("progress emitted while paused")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("file created while paused")
	}
	ctrl <- "resume"
	select {
	case got := <-resCh:
		if got != len(body) {
			t.Fatalf("DownloadOne after resume = %d, want %d", got, len(body))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("DownloadOne did not resume")
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("content mismatch after resume")
	}
	if len(evCh) != 1 {
		t.Errorf("progress events = %d, want 1", len(evCh))
	}
}

func TestDownloadOneCancel(t *testing.T) {
	t.Run("preloaded cancel", func(t *testing.T) {
		var hits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&hits, 1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()
		out := filepath.Join(t.TempDir(), "cancel.mp3")
		ctrl := make(chan string, 1)
		ctrl <- "cancel"
		got := DownloadOne(context.Background(), srv.URL+"/cancel.mp3", out, ctrl, 0, nil)
		if got != -2 {
			t.Fatalf("DownloadOne with cancel = %d, want -2", got)
		}
		if atomic.LoadInt32(&hits) != 0 {
			t.Error("request should not be sent after cancel")
		}
	})

	t.Run("cancel while paused", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("request should not be sent while paused")
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()
		out := filepath.Join(t.TempDir(), "cancelpaused.mp3")
		ctrl := make(chan string, 4)
		ctrl <- "pause"
		resCh := make(chan int, 1)
		var events int32
		go func() {
			resCh <- DownloadOne(context.Background(), srv.URL+"/cancelpaused.mp3", out, ctrl, 0, func(e Event) {
				atomic.AddInt32(&events, 1)
			})
		}()
		time.Sleep(30 * time.Millisecond)
		ctrl <- "cancel"
		select {
		case got := <-resCh:
			if got != -2 {
				t.Fatalf("DownloadOne while paused cancel = %d, want -2", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("DownloadOne stayed blocked after cancel")
		}
		if atomic.LoadInt32(&events) != 0 {
			t.Error("progress emitted after cancel")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Error("file should not exist after paused cancel")
		}
	})

	t.Run("context cancel during request", func(t *testing.T) {
		started := make(chan struct{})
		var once sync.Once
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			once.Do(func() { close(started) })
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}))
		defer srv.Close()
		out := filepath.Join(t.TempDir(), "ctxcancel.mp3")
		ctx, cancel := context.WithCancel(context.Background())
		resCh := make(chan int, 1)
		go func() {
			resCh <- DownloadOne(ctx, srv.URL+"/ctxcancel.mp3", out, nil, 0, nil)
		}()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("request never started")
		}
		cancel()
		select {
		case got := <-resCh:
			if got != -2 {
				t.Fatalf("DownloadOne on context cancel = %d, want -2", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("DownloadOne did not honor context cancel")
		}
	})
}

func TestDownloadEntryShardOffline(t *testing.T) {
	body := patternBody(1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	outDir := filepath.Join(t.TempDir(), "nested", "out")
	job := model.SongRow{
		ID:       "123",
		Name:     "测试",
		Artist:   "歌手",
		Album:    "专辑",
		Duration: "200",
		Ext:      "mp3",
		SizeText: "1 KB",
		Bytes:    len(body),
		Src:      "kuwo",
		URL:      srv.URL + "/song.mp3",
	}
	var events []Event
	res := DownloadEntry(context.Background(), []model.SongRow{job}, outDir, nil, nil, func(e Event) {
		events = append(events, e)
	})
	if len(res) != 3 || res[0] != "1" || res[1] != "0" || res[2] != "0" {
		t.Fatalf("DownloadEntry result = %v, want [1 0 0]", res)
	}
	finalPath := filepath.Join(outDir, "测试 - 歌手.mp3")
	data, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if !bytes.Equal(data, body) {
		t.Fatal("final file content mismatch")
	}
	atPath := filepath.Join(outDir, "@测试 - 歌手.mp3")
	if _, err := os.Stat(atPath); !os.IsNotExist(err) {
		t.Errorf("@ partial file should be renamed away")
	}
	kinds := make([]string, 0, len(events))
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	wantKinds := []string{"resolve", "start", "progress", "done"}
	if strings.Join(kinds, ",") != strings.Join(wantKinds, ",") {
		t.Fatalf("event kinds = %v, want %v", kinds, wantKinds)
	}
	if events[0].Job != 0 || events[1].Job != 0 || events[1].Total != len(body) {
		t.Errorf("start/resolve events unexpected: %+v %+v", events[0], events[1])
	}
	if !strings.HasPrefix(filepath.Base(events[1].Path), "@") {
		t.Errorf("start path should be @-prefixed: %q", events[1].Path)
	}
	if events[3].Path != finalPath || events[3].Bytes != len(body) || events[3].Total != len(body) {
		t.Errorf("done event unexpected: %+v", events[3])
	}
}

func TestParallelDownloadOne(t *testing.T) {
	const n = 4
	bodies := make([][]byte, n)
	servers := make([]*httptest.Server, n)
	for i := 0; i < n; i++ {
		bodies[i] = patternBody(8192 + i*17)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(20 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bodies[i])
		}))
		servers[i] = srv
		defer srv.Close()
	}
	dir := t.TempDir()
	var wg sync.WaitGroup
	results := make([]int, n)
	var mu sync.Mutex
	perJob := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			out := filepath.Join(dir, "song"+strconv.Itoa(idx)+".bin")
			results[idx] = DownloadOne(context.Background(), servers[idx].URL+"/song", out, nil, idx, func(e Event) {
				if e.Kind != "progress" {
					return
				}
				mu.Lock()
				if e.Job >= 0 && e.Job < n {
					perJob[e.Job]++
				}
				mu.Unlock()
			})
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if results[i] != len(bodies[i]) {
			t.Errorf("job %d result = %d, want %d", i, results[i], len(bodies[i]))
		}
		data, err := os.ReadFile(filepath.Join(dir, "song"+strconv.Itoa(i)+".bin"))
		if err != nil {
			t.Fatalf("job %d file missing: %v", i, err)
		}
		if !bytes.Equal(data, bodies[i]) {
			t.Errorf("job %d file content mismatch", i)
		}
		if perJob[i] < 1 {
			t.Errorf("job %d received no progress event", i)
		}
	}
}

func TestSourcesAndNaming(t *testing.T) {
	srcs := Sources()
	if len(srcs) != 6 {
		t.Fatalf("Sources len = %d, want 6", len(srcs))
	}
	if srcs[0].ID != "kuwo" || srcs[0].Name != "酷我" || !srcs[0].Enabled {
		t.Errorf("first source unexpected: %+v", srcs[0])
	}
	if SourceName("kuwo") != "酷我" {
		t.Errorf("SourceName(kuwo) = %q", SourceName("kuwo"))
	}
	if SourceName("nope") != "nope" {
		t.Errorf("SourceName(unknown) = %q", SourceName("nope"))
	}
	foundMigu := false
	for _, s := range srcs {
		if s.ID == "migu" {
			foundMigu = true
			if s.Enabled {
				t.Error("migu should be disabled")
			}
		}
	}
	if !foundMigu {
		t.Error("migu missing from Sources")
	}

	orig := NameOrder()
	defer SetNameOrder(orig)
	SetNameOrder("name_artist")
	if got := NameBase("晴天", "周杰伦"); got != "晴天 - 周杰伦" {
		t.Errorf("NameBase default = %q", got)
	}
	if got := NameBase("纯音乐", ""); got != "纯音乐 - " {
		t.Errorf("NameBase empty artist = %q", got)
	}
	SetNameOrder("artist_name")
	if got := NameBase("晴天", "周杰伦"); got != "周杰伦 - 晴天" {
		t.Errorf("NameBase artist_name = %q", got)
	}
	if got := NameBase("纯音乐", ""); got != " - 纯音乐" {
		t.Errorf("NameBase artist_name empty artist = %q", got)
	}
	SetNameOrder("xxx")
	if got := NameOrder(); got != "name_artist" {
		t.Errorf("SetNameOrder(unknown) -> %q, want name_artist", got)
	}
	if got := LabelBase("晴天 - 周杰伦", "name_artist"); got != "晴天 - 周杰伦" {
		t.Errorf("LabelBase name_artist = %q", got)
	}
	if got := LabelBase("晴天 - 周杰伦", "artist_name"); got != "周杰伦 - 晴天" {
		t.Errorf("LabelBase artist_name = %q", got)
	}
	if got := LabelBase("纯音乐", "artist_name"); got != "纯音乐" {
		t.Errorf("LabelBase no sep = %q", got)
	}

	full := []string{"1", "晴天", "周杰伦", "叶惠美", "269", "flac", "10 MB", "100", "kuwo", ""}
	if SongLabel(full) != "晴天 - 周杰伦" {
		t.Errorf("SongLabel full = %q", SongLabel(full))
	}
	if BaseOf(full) != "晴天 - 周杰伦" {
		t.Errorf("BaseOf full = %q", BaseOf(full))
	}
	short := []string{"1", "晴天"}
	if SongLabel(short) != "" || BaseOf(short) != "" {
		t.Errorf("SongLabel/BaseOf short row should be empty: %q %q", SongLabel(short), BaseOf(short))
	}
	row := model.SongRow{Src: "", URL: "http://x", SizeText: "1 KB", Bytes: 1000}
	if SrcID(row) != "kuwo" || SongURL(row) != "http://x" || !HasSize(row) || SongBytes(row) != 1000 {
		t.Errorf("row accessors unexpected")
	}
	if HasSize(model.SongRow{SizeText: "", Bytes: 1000}) || HasSize(model.SongRow{SizeText: "1 KB", Bytes: 0}) {
		t.Error("HasSize should require both text and bytes")
	}
	if SrcID(model.SongRow{Src: "qq"}) != "qq" {
		t.Error("SrcID non-empty failed")
	}
	if FormatDuration(269) != "4:29" || FormatDuration(0) != "-:-" {
		t.Errorf("FormatDuration unexpected: %q %q", FormatDuration(269), FormatDuration(0))
	}
}

func TestFlagsAndErrMsg(t *testing.T) {
	if !HasFlag([]string{"lyric", "lyriconly"}, "lyric") || HasFlag([]string{"lyric"}, "lyriconly") {
		t.Error("HasFlag failed")
	}
	if !IsLyricName("a.lrc") || !IsLyricName("a.lrcx") || IsLyricName("a.mp3") {
		t.Error("IsLyricName failed")
	}
	if got := ErrMsg(errors.New("首行原因\n[位置] 第二行")); got != "首行原因" {
		t.Errorf("ErrMsg multiline = %q", got)
	}
	if got := ErrMsg(nil); got != "未知错误" {
		t.Errorf("ErrMsg(nil) = %q", got)
	}
	if got := ErrMsg(errors.New("")); got != "未知错误" {
		t.Errorf("ErrMsg(empty) = %q", got)
	}
}

func TestLocalFiles(t *testing.T) {
	manual := t.TempDir()
	write := func(dir, name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	write(manual, "@半截 - 歌手.mp3", []byte("x"))
	halfRow := model.SongRow{Name: "半截", Artist: "歌手"}
	if got := FindLocal(halfRow, manual); got != "" {
		t.Errorf("FindLocal should ignore @ file, got %q", got)
	}
	if got := ResolveLocals([]model.SongRow{halfRow}, manual)[0]; got != "" {
		t.Errorf("ResolveLocals should ignore @ file, got %q", got)
	}

	fullPath := write(manual, "完整 - 歌手.mp3", []byte("x"))
	write(manual, "@完整 - 歌手.mp3", []byte("half"))
	write(manual, "完整 - 歌手.lrc", []byte("[00:00]x"))
	fullRow := model.SongRow{Name: "完整", Artist: "歌手"}
	if got := FindLocal(fullRow, manual); got != fullPath {
		t.Errorf("FindLocal = %q, want %q", got, fullPath)
	}
	if got := ResolveLocals([]model.SongRow{fullRow}, manual)[0]; got != fullPath {
		t.Errorf("ResolveLocals = %q, want %q", got, fullPath)
	}

	write(manual, "只有歌词 - 歌手.lrc", []byte("[00:00]x"))
	lyricRow := model.SongRow{Name: "只有歌词", Artist: "歌手"}
	if got := FindLocal(lyricRow, manual); got != "" {
		t.Errorf("FindLocal should ignore lyric-only, got %q", got)
	}
	if got := ResolveLocals([]model.SongRow{lyricRow}, manual)[0]; got != "" {
		t.Errorf("ResolveLocals should ignore lyric-only, got %q", got)
	}

	preview := make([]byte, 252992)
	previewPath := write(manual, "提示音 - 歌手.mp3", preview)
	if !TrialLocalFile(previewPath) {
		t.Error("TrialLocalFile should detect known preview size")
	}
	if TrialLocalFile("") || TrialLocalFile(filepath.Join(manual, "missing.mp3")) {
		t.Error("TrialLocalFile should be false for empty/missing")
	}
	previewRow := model.SongRow{Name: "提示音", Artist: "歌手"}
	if got := ResolveLocals([]model.SongRow{previewRow}, manual)[0]; got != "" {
		t.Errorf("ResolveLocals should skip trial preview, got %q", got)
	}
	cache := t.TempDir()
	cachePath := write(cache, "提示音 - 歌手.mp3", []byte("normal"))
	if got := ResolveLocals2([]model.SongRow{previewRow}, manual, cache)[0]; got != cachePath {
		t.Errorf("ResolveLocals2 fallback = %q, want %q", got, cachePath)
	}
}

func TestDownloadOneAppliesSourceHeaders(t *testing.T) {
	var gotUA, gotRef string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotRef = r.Header.Get("Referer")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "a.mp3")
	got := downloadOne(context.Background(), srv.URL+"/a.mp3", out, "netease", nil, 0, nil)
	if got != 5 {
		t.Fatalf("downloadOne = %d, want 5", got)
	}
	if !strings.Contains(gotRef, "music.163.com") {
		t.Fatalf("netease Referer not applied: %q", gotRef)
	}
	if !strings.Contains(gotUA, "Chrome") {
		t.Fatalf("netease UA not applied: %q", gotUA)
	}
}
