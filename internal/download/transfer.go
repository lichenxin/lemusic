package download

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/kuwo"
	"github.com/lichenxin/lemusic/internal/source/thirdparty"
)

const idleReadTimeout = 60 * time.Second

var dlClient = func() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	return &http.Client{
		Transport: tr,
	}
}()

var resolveDirectURL = DirectURL

type idleTimeoutBody struct {
	rc     io.ReadCloser
	timer  *time.Timer
	cancel context.CancelFunc
}

func (b *idleTimeoutBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if n > 0 {
		b.timer.Reset(idleReadTimeout)
	}
	return n, err
}

func (b *idleTimeoutBody) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.rc.Close()
}

// waitCmd mirrors the original waitcmd: a non-blocking receive of one command;
// "pause" blocks until "resume" (proceed), "cancel" (cancel) or channel close
// (treated as cancel once paused).
func waitCmd(ctx context.Context, ctrl <-chan string) string {
	if ctrl == nil {
		return ""
	}
	select {
	case <-ctx.Done():
		return "cancel"
	case s, ok := <-ctrl:
		if !ok {
			return ""
		}
		if s != "pause" {
			return s
		}
		for {
			select {
			case <-ctx.Done():
				return "cancel"
			case s2, ok2 := <-ctrl:
				if !ok2 {
					return "cancel"
				}
				if s2 == "resume" {
					return ""
				}
				if s2 == "cancel" {
					return "cancel"
				}
			}
		}
	default:
		return ""
	}
}

// DownloadOne downloads one file with 1 MB Range chunks and resume support.
//
// Return value semantics follow the original dl_one:
//   - > 0: success, number of bytes on disk
//   - -2: cancelled (ctrl "cancel", closed channel while paused, or ctx done)
//   - -1: failure (retries exhausted, empty 206, 416 with empty local file, I/O error)
//   - 0: only possible when the server answers 200 with an empty body; callers
//     treat <= 0 as failure.
//
// A local existing file is resumed from its current size. A 200 response
// (server ignores Range) overwrites the file completely. A 416 with a non-empty
// local file is treated as already complete and returns the local size.
// Progress events are emitted as progress{Job,Bytes,Total,Path}; nothing is
// emitted while paused.
func DownloadOne(ctx context.Context, link, outPath string, ctrl <-chan string, jobIdx int, onEvent EventFunc) int {
	return downloadOne(ctx, link, outPath, "kuwo", ctrl, jobIdx, onEvent)
}

// downloadOne is the internal implementation that applies the source-specific
// request headers (User-Agent / Referer / Origin) before requesting chunks.
func downloadOne(ctx context.Context, link, outPath, src string, ctrl <-chan string, jobIdx int, onEvent EventFunc) int {
	if ctx == nil {
		ctx = context.Background()
	}
	readBuf := make([]byte, 64*1024)
	got := fileSize(outPath)
	total := -1
	retries := 0
	for {
		if waitCmd(ctx, ctrl) == "cancel" {
			return -2
		}
		if ctx.Err() != nil {
			return -2
		}
		end := got + ChunkSize - 1
		reqCtx, cancelReq := context.WithCancel(ctx)
		idle := time.AfterFunc(idleReadTimeout, cancelReq)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, link, nil)
		if err != nil {
			idle.Stop()
			cancelReq()
			return -1
		}
		PrepareFor(req, src)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", got, end))
		resp, err := dlClient.Do(req)
		if err != nil {
			idle.Stop()
			cancelReq()
			if ctx.Err() != nil {
				return -2
			}
			retries++
			if retries > MaxRetry {
				return -1
			}
			continue
		}
		resp.Body = &idleTimeoutBody{rc: resp.Body, timer: idle, cancel: cancelReq}
		status := resp.StatusCode
		if status == http.StatusOK {
			f, ferr := os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
			if ferr != nil {
				resp.Body.Close()
				return -1
			}
			totalOK := -1
			if resp.ContentLength > 0 {
				totalOK = int(resp.ContentLength)
			}
			buf := readBuf
			written := 0
			lastEmit := 0
			var rerr error
			for {
				nr, er := resp.Body.Read(buf)
				if nr > 0 {
					if _, werr := f.Write(buf[:nr]); werr != nil {
						_ = f.Close()
						resp.Body.Close()
						return -1
					}
					written += nr
					if written-lastEmit >= ChunkSize || (totalOK > 0 && written >= totalOK) {
						emit(onEvent, Event{Kind: "progress", Job: jobIdx, Bytes: written, Total: totalOK, Path: outPath})
						lastEmit = written
					}
				}
				if er != nil {
					rerr = er
					break
				}
			}
			cerr := f.Close()
			resp.Body.Close()
			if rerr != nil && rerr != io.EOF {
				if ctx.Err() != nil {
					return -2
				}
				return -1
			}
			if cerr != nil {
				return -1
			}
			if written == 0 {
				return 0
			}
			if lastEmit != written {
				emit(onEvent, Event{Kind: "progress", Job: jobIdx, Bytes: written, Total: written, Path: outPath})
			}
			return written
		}
		if status == http.StatusRequestedRangeNotSatisfiable {
			resp.Body.Close()
			if got > 0 {
				return got
			}
			retries++
			if retries > 1 {
				return -1
			}
			continue
		}
		if status != http.StatusPartialContent {
			resp.Body.Close()
			retries++
			if retries > MaxRetry {
				return -1
			}
			continue
		}
		contentRange := resp.Header.Get("Content-Range")
		flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
		if got == 0 {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, ferr := os.OpenFile(outPath, flags, 0644)
		if ferr != nil {
			resp.Body.Close()
			return -1
		}
		blen := 0
		var rerr error
		var werr error
		for {
			nr, er := resp.Body.Read(readBuf)
			if nr > 0 {
				if _, e := f.Write(readBuf[:nr]); e != nil {
					werr = e
					break
				}
				blen += nr
			}
			if er != nil {
				rerr = er
				break
			}
		}
		resp.Body.Close()
		cerr := f.Close()
		if werr != nil || cerr != nil {
			return -1
		}
		if rerr != nil && rerr != io.EOF {
			if ctx.Err() != nil {
				return -2
			}
			// Drop bytes appended by this failed chunk so the retry resumes
			// from the last complete offset instead of duplicating them.
			if err := os.Truncate(outPath, int64(got)); err != nil {
				return -1
			}
			retries++
			if retries > MaxRetry {
				return -1
			}
			continue
		}
		if blen == 0 {
			if got > 0 {
				return got
			}
			return -1
		}
		got = fileSize(outPath)
		if t := thirdparty.TotalFromRange(contentRange); t > 0 {
			total = t
		}
		emit(onEvent, Event{Kind: "progress", Job: jobIdx, Bytes: got, Total: total, Path: outPath})
		retries = 0
		if total > 0 {
			if got >= total {
				return got
			}
			if blen < ChunkSize {
				retries++
				if retries > MaxRetry {
					return -1
				}
				continue
			}
		} else {
			if blen < ChunkSize {
				return got
			}
		}
	}
}

// DownloadEntryShard processes the jobs belonging to shard (index % nshards == shard)
// and returns [ok, fail, lrcok] as decimal strings. flags: "lyric" downloads the
// sidecar .lrc along with audio; "lyriconly" skips audio and downloads only lyrics.
func DownloadEntryShard(ctx context.Context, jobs []model.SongRow, outDir string, flags []string, shard, nshards int, ctrl <-chan string, onEvent EventFunc) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	if nshards < 1 {
		nshards = 1
	}
	if shard < 0 {
		shard = 0
	}
	ok := 0
	fail := 0
	lrcok := 0
	mine := (len(jobs) - shard + nshards - 1) / nshards
	if mine < 0 {
		mine = 0
	}
	wantLyric := HasFlag(flags, "lyric") || HasFlag(flags, "lyriconly")
	lyricOnly := HasFlag(flags, "lyriconly")
	if st, err := os.Stat(outDir); err != nil || !st.IsDir() {
		if err := os.MkdirAll(outDir, 0755); err != nil {
			emit(onEvent, Event{Kind: "fatal", Err: "无法创建目录：" + outDir})
			return []string{"0", strconv.Itoa(mine), "0"}
		}
	}
	mode := model.LyricMode()
	for i := shard; i < len(jobs); i += nshards {
		if waitCmd(ctx, ctrl) == "cancel" {
			emit(onEvent, Event{Kind: "cancelled", Job: i})
			break
		}
		if ctx.Err() != nil {
			emit(onEvent, Event{Kind: "cancelled", Job: i})
			break
		}
		job := jobs[i]
		base := model.SanitizeFilename(NameBase(job.Name, job.Artist))
		lrcOut := filepath.Join(outDir, base+".lrc")
		if lyricOnly {
			emit(onEvent, Event{Kind: "start", Job: i, Path: lrcOut})
			lb := SaveLyricSafe(job, lrcOut, jobSrc(job), mode)
			if lb > 0 {
				ok++
				lrcok++
				emit(onEvent, Event{Kind: "done", Job: i, Bytes: lb, Path: lrcOut})
				emit(onEvent, Event{Kind: "lyric", Job: i, Bytes: lb, Path: lrcOut})
			} else {
				fail++
				emit(onEvent, Event{Kind: "fail", Job: i, Err: "这首没有歌词"})
			}
			continue
		}
		emit(onEvent, Event{Kind: "resolve", Job: i})
		link := job.URL
		if link == "" {
			link = resolveDirectURL(ctx, jobSrc(job), job.ID)
		}
		if link == "" {
			fail++
			emit(onEvent, Event{Kind: "fail", Job: i, Err: "取直链失败"})
		} else {
			realExt := kuwo.ExtFromURL(link)
			if realExt == "" {
				realExt = job.Ext
			}
			if realExt == "" {
				realExt = "flac"
			}
			finalPath := filepath.Join(outDir, base+"."+realExt)
			outPath := filepath.Join(outDir, "@"+base+"."+realExt)
			if fileSize(outPath) <= 0 && fileSize(finalPath) > 0 {
				outPath = finalPath
			}
			emit(onEvent, Event{Kind: "start", Job: i, Total: job.Bytes, Path: outPath})
			got := downloadOne(ctx, link, outPath, jobSrc(job), ctrl, i, onEvent)
			if got <= 0 && got != -2 {
				// The URL captured during search/resolution may have expired;
				// resolve a fresh link and retry once from scratch.
				clearDirectURLCache(jobSrc(job), job.ID)
				if fresh := resolveDirectURL(ctx, jobSrc(job), job.ID); fresh != "" && fresh != link {
					if outPath != finalPath {
						_ = os.Remove(outPath)
					}
					got = downloadOne(ctx, fresh, outPath, jobSrc(job), ctrl, i, onEvent)
				}
			}
			if got > 0 {
				realPath := outPath
				if outPath != finalPath && !HasFlag(flags, "stream") {
					if finalizeDownload(outPath, finalPath) {
						realPath = finalPath
					}
				}
				ok++
				emit(onEvent, Event{Kind: "done", Job: i, Bytes: got, Total: job.Bytes, Path: realPath})
			} else if got == -2 {
				emit(onEvent, Event{Kind: "cancelled", Job: i})
				break
			} else {
				fail++
				emit(onEvent, Event{Kind: "fail", Job: i, Err: "下载失败（网络中断或直链失效）"})
			}
		}
		if wantLyric {
			lb := SaveLyricSafe(job, lrcOut, jobSrc(job), mode)
			if lb > 0 {
				lrcok++
				emit(onEvent, Event{Kind: "lyric", Job: i, Bytes: lb, Path: lrcOut})
			}
		}
	}
	return []string{strconv.Itoa(ok), strconv.Itoa(fail), strconv.Itoa(lrcok)}
}

// DownloadEntry is the single-worker entry (shard 0 of 1).
func DownloadEntry(ctx context.Context, jobs []model.SongRow, outDir string, flags []string, ctrl <-chan string, onEvent EventFunc) []string {
	return DownloadEntryShard(ctx, jobs, outDir, flags, 0, 1, ctrl, onEvent)
}

func finalizeDownload(outPath, finalPath string) bool {
	if fileExists(finalPath) {
		if err := os.Remove(finalPath); err != nil {
			return false
		}
	}
	if err := os.Rename(outPath, finalPath); err != nil {
		return false
	}
	return true
}
