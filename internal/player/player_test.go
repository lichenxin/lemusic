package player

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichenxin/lemusic/internal/lyric"
)

// ==================== fake sound backend ====================

type fakeBackend struct {
	duration float64
	loadErr  error
	seekErr  error
	sounds   []*fakeSound
	onNew    func(idx int, s *fakeSound)
}

func (b *fakeBackend) factory() Sound {
	s := &fakeSound{backend: b, dur: b.duration, loadErr: b.loadErr, seekErr: b.seekErr}
	idx := len(b.sounds)
	b.sounds = append(b.sounds, s)
	if b.onNew != nil {
		b.onNew(idx, s)
	}
	return s
}

func (b *fakeBackend) last() *fakeSound {
	if len(b.sounds) == 0 {
		return nil
	}
	return b.sounds[len(b.sounds)-1]
}

type fakeSound struct {
	backend   *fakeBackend
	loadErr   error
	seekErr   error
	loadPath  string
	loaded    bool
	playing   bool
	pos       float64
	dur       float64
	vol       float64
	atEndFlag bool
	closed    bool

	loadCount  int
	playCount  int
	stopCount  int
	seekCount  int
	closeCount int
	volCount   int
}

func (f *fakeSound) Load(path string) error {
	f.loadCount++
	if f.loadErr != nil {
		return f.loadErr
	}
	f.loadPath = path
	f.loaded = true
	return nil
}

func (f *fakeSound) Play() error {
	f.playCount++
	f.playing = true
	return nil
}

func (f *fakeSound) Stop() error {
	f.stopCount++
	f.playing = false
	return nil
}

func (f *fakeSound) Position() float64 { return f.pos }
func (f *fakeSound) Duration() float64 { return f.dur }

func (f *fakeSound) SetVolume(v float64) error {
	f.volCount++
	f.vol = v
	return nil
}

func (f *fakeSound) Close() error {
	f.closeCount++
	f.closed = true
	f.playing = false
	return nil
}

func (f *fakeSound) Seek(sec float64) error {
	f.seekCount++
	if f.seekErr != nil {
		return f.seekErr
	}
	f.pos = sec
	return nil
}

func (f *fakeSound) IsAtEnd() bool {
	return f.atEndFlag || (f.dur > 0 && f.pos >= f.dur-1e-9)
}

// ==================== helpers ====================

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatalf("FAIL: %s", msg)
	}
}

func near(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func intEq(got, want int) bool { return got == want }

// ==================== original test_player_state translations ====================

func TestScanAndIncrementalScan(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "b.mp3"), "x")
	writeFile(t, filepath.Join(dir, "a.flac"), "x")
	writeFile(t, filepath.Join(dir, "C.MP3"), "x")
	writeFile(t, filepath.Join(dir, "note.txt"), "x")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	p := New(nil)
	n := p.Scan(dir)
	check(t, n == 3, "扫到 3 个音频（.txt 与子目录都不算）")
	sorted := len(p.List) == 3 &&
		basename(p.List[0]) == "a.flac" &&
		basename(p.List[1]) == "b.mp3" &&
		basename(p.List[2]) == "C.MP3"
	check(t, sorted, "按文件名排序且大写扩展名也认（a.flac, b.mp3, C.MP3）")
	check(t, p.Index == 0, "扫完默认选中第 0 首")
	check(t, p.CurrentName() == "a.flac", "current_name 给出文件名（不是全路径）")
	check(t, p.Count() == 3, "count() 与 list 一致")
	check(t, p.LocalCount() == 3, "local_count：扫目录模式每首都是本地文件")
	check(t, p.LocalFileAt(0) == p.List[0] && p.LocalFileAt(99) == "", "local_file_at：扫目录模式给全路径 / 越界给空串")

	inc := New(nil)
	cand := inc.ScanBegin(dir)
	check(t, cand == 3 && inc.Count() == 0 && inc.IsScanning(), "增量扫描：候选 3 个、还没上屏、is_scanning 为真")
	incLeft := inc.ScanStep(1)
	check(t, inc.Count() == 1 && incLeft == 2 && inc.IsScanning(), "增量扫描：一批 1 条 ⇒ 已上屏 1、还剩 2")
	incLeft = inc.ScanStep(1)
	check(t, inc.Count() == 2 && incLeft == 1, "增量扫描：再来 1 条 ⇒ 已上屏 2、还剩 1")
	incLeft = inc.ScanStep(5)
	check(t, incLeft == 0 && !inc.IsScanning(), "增量扫描：预算多于剩余 ⇒ 扫完、剩 0、is_scanning 变假")
	check(t, inc.Count() == 3 && inc.Index == 0 && inc.ScanTotal() == 3 &&
		basename(inc.List[0]) == "a.flac" &&
		basename(inc.List[1]) == "b.mp3" &&
		basename(inc.List[2]) == "C.MP3", "增量扫描：总数 / 默认选中 / 顺序与同步扫描一致")
}

func TestLoopModesAndBoundaries(t *testing.T) {
	p := New(nil)
	p.SetList([]string{"a.flac", "b.mp3", "C.MP3"})

	p.LoopMode = LoopAll
	p.Index = 2
	check(t, p.NextIndexOnEnd() == 0, "LOOP_ALL：最后一首放完 -> 回到 0")
	p.LoopMode = LoopOff
	check(t, p.NextIndexOnEnd() == -1, "LOOP_OFF：最后一首放完 -> 该停（-1）")
	p.Index = 0
	check(t, p.NextIndexOnEnd() == 1, "LOOP_OFF：第一首放完 -> 就是第二首")
	p.LoopMode = LoopOne
	p.Index = 1
	check(t, p.NextIndexOnEnd() == 1, "LOOP_ONE：放完还是自己")

	empty := New(nil)
	check(t, empty.NextIndexOnEnd() == -1 && empty.NextIndex() == -1 && empty.PrevIndex() == -1,
		"空列表：三种推进都给 -1（不越界）")
	check(t, empty.Current() == "" && empty.CurrentName() == "", "空列表：current() 给空串")

	p.LoopMode = LoopOff
	p.Index = 0
	check(t, p.PrevIndex() == -1, "LOOP_OFF：第一首按上一首 -> -1")
	p.Index = 2
	check(t, p.NextIndex() == -1, "LOOP_OFF：最后一首按下一首 -> -1")
	p.LoopMode = LoopAll
	check(t, p.NextIndex() == 0 && p.PrevIndex() == 1, "LOOP_ALL：首尾互绕")
}

func TestSafeFailureAndBounds(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.mp3"), "x")

	q := New(nil)
	q.Scan(dir)
	okPlay := q.PlayIndex(0)
	check(t, !okPlay && q.Err != "", "假文件/无设备：play_index 安全失败并写清原因")
	check(t, !q.Playing && q.Index == 0, "失败后状态一致（playing=false、index 仍指向该首）")

	// 没在播时 next()/toggle() 不崩
	q.Next()
	q.Toggle()
	q.Close()

	p := New(nil)
	p.SetList([]string{"a.flac", "b.mp3", "C.MP3"})
	p.Index = 0
	beforeIdx := p.Index
	check(t, !p.PlayIndex(99), "play_index 越界 -> 安全失败")
	check(t, p.Index == beforeIdx, "越界失败不动当前下标")

	// 带失败 Load 的后端也必须安全失败并保留旧 Sound。
	b := &fakeBackend{loadErr: errors.New("bad file")}
	q2 := New(b.factory)
	q2.Scan(dir)
	check(t, !q2.PlayIndex(0) && q2.Err != "" && !q2.Playing && q2.Index == 0,
		"Load 失败：安全失败、Err 写清")
	if len(b.sounds) == 1 {
		check(t, b.sounds[0].closed, "失败的临时 Sound 应被关闭")
	}
	q2.Close()
}

func TestIsAudioAtPrefix(t *testing.T) {
	sA := New(nil)
	check(t, !sA.IsAudio("@半截 - 歌手.mp3") && sA.IsAudio("完整 - 歌手.mp3"),
		"is_audio：@ 半截文件不当音频，完整文件当音频")
	check(t, !sA.IsAudio("note.txt"), "is_audio：非音频扩展名")
	check(t, sA.IsAudio("x.FLAC") && sA.IsAudio("x.m4a"), "is_audio：大小写扩展名都认")
}

func TestSeekGateAndIndexOf(t *testing.T) {
	s1 := New(nil)
	check(t, !s1.CanSeek(), "闸门：什么都没播 -> 不许拖")
	s1.SetList([]string{"后来 - 刘若英.flac", "夜曲 - 周杰伦.mp3"})
	s1.Index = 0
	check(t, !s1.CanSeek(), "闸门：选了歌但声音对象还没建 -> 不许拖")
	s1.Streaming = true
	check(t, s1.CanSeek(), "闸门：边下边播 -> 允许拖")
	s1.Streaming = false
	check(t, s1.IndexOf("夜曲 - 周杰伦.mp3") == 1, "按名找下标：命中 -> 1")
	check(t, s1.IndexOf("D:\\music\\夜曲 - 周杰伦.mp3") == 1, "按名找下标：只比 basename（带目录也认）")
	check(t, s1.IndexOf("不存在.mp3") == -1, "按名找下标：没有这首 -> -1")
	check(t, s1.IndexOf("") == -1, "按名找下标：空串 -> -1")
	check(t, !s1.SeekSeconds(3.0), "按秒跳：没有声音对象 -> 安全失败")
}

func TestLyricLazyLoadAndQueueLateLyrics(t *testing.T) {
	tdir := t.TempDir()
	tname := "测试歌 - 测试歌手"
	writeFile(t, filepath.Join(tdir, tname+".mp3"), "x")
	writeFile(t, filepath.Join(tdir, tname+".lrc"),
		"[ti:测试]\n[00:00.00]第一句\n[00:04.00]第二句\n[00:08.00]第三句\n")

	s2 := New(nil)
	s2.Scan(tdir)
	check(t, s2.Count() == 1 && s2.Index == 0, "歌词：扫目录后拿到这首")
	check(t, s2.LyricCount() == 3, "歌词：句数 = 3（[ti:] 不算）")
	check(t, s2.LyricTextAt(1) == "第二句", "歌词：第 2 句文字")
	check(t, int(s2.LyricTime(2)*10.0) == 80, "歌词：第 3 句时间 = 8.0 秒")
	check(t, s2.LyricTextAt(99) == "" && s2.LyricTextAt(-1) == "", "歌词：越界取词 -> 空串")
	check(t, s2.LyricTime(99) < 0.0, "歌词：越界取时间 -> -1")
	check(t, s2.LyricIndex() == 0, "歌词：位置 0 秒 -> 停在第 1 句")
	check(t, s2.LyricProgress() == 0.0, "句内进度：位置 0 -> 0%")

	tdir2 := t.TempDir()
	s3 := New(nil)
	s3.SetQueue([]string{"晚到 - 歌手"}, []string{""}, []string{"晚到 - 歌手"}, tdir2)
	s3.Index = 0
	check(t, s3.LrcPath() == filepath.Join(tdir2, "晚到 - 歌手.lrc"), "队列里没下载的那首：歌词路径 = 输出目录同名 .lrc")
	check(t, s3.LyricCount() == 0, "歌词还没到 -> 空歌词")
	writeFile(t, filepath.Join(tdir2, "晚到 - 歌手.lrc"), "[00:00.00]第一句\n[00:05.00]第二句\n")
	check(t, s3.LyricCount() == 2, "歌词晚到也能补读")
	check(t, s3.LyricTextAt(1) == "第二句", "补读后取词正确")
}

func TestLyricOverwriteReload(t *testing.T) {
	tdir3 := t.TempDir()
	nm3 := "覆盖测 - 歌手"
	writeFile(t, filepath.Join(tdir3, nm3+".mp3"), "x")
	writeFile(t, filepath.Join(tdir3, nm3+".lrc"), "[00:01.00]普通一句\n")

	s4 := New(nil)
	s4.Scan(tdir3)
	check(t, s4.LyricCount() == 1 && s4.LyricWordCount() == 0, "覆盖重读：先读到纯 LRC（逐字条 = 0）")
	writeFile(t, filepath.Join(tdir3, nm3+".lrc"), "[00:01.00]<1000,200>逐<1300,200>字<1600,200>版\n")
	check(t, s4.LyricWordCount() == 3 && s4.LyricTextAt(0) == "逐字版", "覆盖重读：文件换了自动重读（逐字条 = 3）")
}

func TestQueueAndStreamingPureState(t *testing.T) {
	pq := New(nil)
	check(t, !pq.HasQueue(), "没喂队列 -> has_queue=false")
	check(t, pq.Count() == 0, "没喂队列 -> count() 跟着 list 走")

	pq.SetQueue([]string{"A - a", "B - b"}, []string{"D:/x/A - a.mp3", ""}, []string{"A - a", "B - b"}, "D:/x")
	check(t, pq.Count() == 2 && pq.HasQueue(), "喂了队列 -> count() = 队列长")
	check(t, pq.NameAt(1) == "B - b", "name_at 取显示名")
	check(t, pq.LocalAt(0) == "D:/x/A - a.mp3" && pq.LocalAt(1) == "", "local_at：已下载有路径 / 没下过是空串")
	check(t, pq.IndexOf("D:/x/A - a.mp3") == 0, "index_of 按本地路径命中")
	check(t, pq.IndexOf("") == -1, "index_of：空串匹配不上")
	check(t, pq.Count() == 2 && pq.LocalAt(1) == "", "current()（未下载那首）=> 空串")
	check(t, pq.LocalCount() == 1, "local_count：队列模式只数已下载的（1/2）")
	check(t, pq.LocalFileAt(0) == "D:/x/A - a.mp3" && pq.LocalFileAt(1) == "", "local_file_at：队列模式未下载给空串")

	pq.Streaming = true
	pq.StreamDone = false
	pq.StreamTotal = 1000
	pq.StreamGot = 250
	check(t, near(pq.BufRatio(), 0.25), "buf_ratio = 已下 / 总量")
	pq.StreamTotal = 0
	check(t, near(pq.BufRatio(), 1.0), "总量未知 -> buf_ratio 当 1")
	pq.StreamTotal = 1000
	pq.StreamDone = true
	check(t, near(pq.BufRatio(), 1.0), "整首下完 -> buf_ratio = 1")
	check(t, near(pq.AvailSeconds(), pq.Duration()), "下完 -> avail_seconds = duration")
	check(t, pq.IsStreaming() && !pq.IsWaiting(), "is_streaming / is_waiting 如实反映状态")

	pq.WantStream = true
	pq.WantIndex = 3
	check(t, pq.TakeStreamRequest() == 3 && pq.TakeStreamRequest() == -1, "take_stream_request：取走一次有值、再取就是 -1")

	pq.SetQueue([]string{"C - c"}, []string{""}, []string{"C - c"}, "D:/x")
	check(t, !pq.IsStreaming() && !pq.IsWaiting() && near(pq.BufRatio(), 1.0) && pq.TakeStreamRequest() == -1,
		"换队后流式状态清干净")

	// streamOpened 守卫
	check(t, !pq.StreamOpened, "初始 / 换队后：streamOpened=false")
	check(t, pq.Duration() == 0.0, "流的声没建起来 => duration 报 0")
	check(t, pq.Position() == pq.ShadowPos, "流的声没建起来 => position 用影子位置")
	pq.Streaming = true
	pq.StreamOpened = true
	pq.ResetStream()
	check(t, !pq.StreamOpened && !pq.Streaming, "reset_stream 必须把 streamOpened 一起清掉")

	// streamBuiltBytes 守卫
	check(t, pq.StreamBuiltBytes == 0, "新播放器 / 换队后：建声字节快照为 0")
	pq.StreamGot = 4000
	pq.StreamBuiltBytes = 2500
	check(t, pq.StreamGot > pq.StreamBuiltBytes, "文件比建声时长 => 只是播到了旧末尾")
	pq.StreamBuiltBytes = 4000
	check(t, !(pq.StreamGot > pq.StreamBuiltBytes), "一样长 => 这才算真放完")
	pq.ResetStream()
	check(t, pq.StreamBuiltBytes == 0 && pq.StreamGot == 0, "reset_stream 必须把 streamBuiltBytes 一起清掉")
}

// ==================== lyric pure helpers (translated from test_player_state) ====================

func TestLyricHelpersFromOriginalTests(t *testing.T) {
	// ⑦ filename split
	check(t, lyric.SplitTitle("夜曲 - 周杰伦.mp3") == "夜曲", "拆名歌名")
	check(t, lyric.SplitArtist("夜曲 - 周杰伦.mp3") == "周杰伦", "拆名歌手")
	check(t, lyric.SplitTitle("后来 - 刘若英.flac") == "后来" && lyric.SplitArtist("后来 - 刘若英.flac") == "刘若英", "拆名真实样例")
	check(t, lyric.SplitArtist("随便一首.mp3") == "" && lyric.SplitTitle("随便一首.mp3") == "随便一首", "无分隔符")
	check(t, lyric.SplitTitle("A - B - C.mp3") == "A - B" && lyric.SplitArtist("A - B - C.mp3") == "C", "按最后一处切")
	check(t, lyric.StripExt("a.b.mp3") == "a.b", "去扩展名")

	// ⑨ lyric parse
	L1 := lyric.LrcFromText("[00:12.34]第一句\n[00:20.00]第二句\n")
	check(t, len(L1.Secs) == 2 && int(L1.Secs[0]*100.0) == 1234 && int(L1.Secs[1]*100.0) == 2000, "歌词两条时间")
	check(t, L1.Texts[0] == "第一句" && L1.Texts[1] == "第二句", "歌词文本取对")
	L2 := lyric.LrcFromText("[ti:歌名]\n[ar:歌手]\n[by:某人]\n[00:01]正文\n")
	check(t, len(L2.Secs) == 1 && L2.Texts[0] == "正文", "元信息行跳过")
	L3 := lyric.LrcFromText("[00:05][00:09]同一句\n")
	check(t, len(L3.Secs) == 2 && L3.Texts[0] == "同一句" && L3.Texts[1] == "同一句", "多时间标签拆成两条")
	L4 := lyric.LrcFromText("[00:30.00]后\n[00:10.00]前\n")
	check(t, L4.Texts[0] == "前" && L4.Texts[1] == "后", "输入乱序按时间排好")
	L5 := lyric.LrcFromText("[00:07.5]半秒一位\n")
	check(t, len(L5.Secs) == 1 && int(L5.Secs[0]*10.0) == 75, "一位小数也认")
	check(t, len(lyric.LrcFromText("").Secs) == 0, "空串空表")
	L6 := lyric.LrcFromText("就是一行普通文字\n")
	check(t, len(L6.Secs) == 1 && L6.Untimed && L6.Secs[0] < 0.0 && L6.Texts[0] == "就是一行普通文字", "纯文本歌词 untimed")
	check(t, lyric.LrcIndexAt(L1.Secs, 3.0) == -1, "还没到第一句 -1")
	check(t, lyric.LrcIndexAt(L1.Secs, 15.0) == 0, "12.34~20 之间第 0 句")
	check(t, lyric.LrcIndexAt(L1.Secs, 99.0) == 1, "过了最后一句最后一句")

	// ⑫ wrap
	wp := lyric.WrapUnits("一二三四五", 6)
	check(t, len(wp) == 2 && wp[0] == "一二三" && wp[1] == "四五", "折行汉字 3+2")
	wa := lyric.WrapUnits("abcdefg", 4)
	check(t, len(wa) == 2 && wa[0] == "abcd" && wa[1] == "efg", "折行 ASCII 4+3")
	wm := lyric.WrapUnits("ab你cd", 5)
	check(t, len(wm) == 2 && wm[0] == "ab你c" && wm[1] == "d", "折行混排")
	check(t, len(lyric.WrapUnits("短句", 20)) == 1, "能放下不折")
	check(t, len(lyric.WrapUnits("", 10)) == 0, "空串空表")
	check(t, len(lyric.WrapUnits("一二三", 1)) >= 2, "上限过小按 4 兜底")
	check(t, lyric.IsWideCp('你') && !lyric.IsWideCp('a'), "判宽")

	// ⑬ stage
	check(t, lyric.LyricStage(0.0, 5.0, 9.0, false, true) == 1, "空档前奏")
	check(t, lyric.LyricStage(0.0, 0.0, 4.0, false, true) == 0, "0:00 不提示")
	check(t, lyric.LyricStage(10.5, 10.0, 20.0, true, true) == 0, "刚唱不提示")
	check(t, lyric.LyricStage(13.0, 10.0, 20.0, true, true) == 2, "间奏")
	check(t, lyric.LyricStage(12.0, 10.0, 14.0, true, true) == 0, "普通间隔不提示")
	check(t, lyric.LyricStage(13.0, 10.0, -1.0, true, false) == 0, "最后一句不猜")

	// ⑭ word lyrics
	e1 := lyric.LrcFromText("[00:10.00]<10500,9500>你<11000,10000>好<12400,10600>呀\n")
	check(t, len(e1.Texts) == 1 && e1.Texts[0] == "你好呀", "逐字标签剥掉")
	check(t, len(e1.WtLine) == 3 && int(e1.WtSec[0]*1000.0) == 10000 && int(e1.WtEnd[0]*1000.0) == 10500, "逐字起止")
	check(t, int(e1.WtEnd[2]*1000.0) == 12400, "第 3 字结束")
	e2 := lyric.LrcFromText("[00:10.00]你好\n[00:10.00]<0,0>Hello\n")
	check(t, len(e2.Texts) == 1 && e2.Texts[0] == "你好 Hello", "译文行并到上一句")
	e3 := lyric.LrcFromText("[00:10.00]普通歌词\n")
	check(t, len(e3.WtLine) == 0, "普通 lrc 逐字段为空")

	v1 := lyric.LrcFromText("[00:10.00]<0,0>a<200,0>b<400,0>c\n[00:11.00]<11000,0>下\n")
	check(t, lyric.WordCountAt(v1, 0) == 3, "逐字校验干净数据")
	v2 := lyric.LrcFromText("[00:10.00]<2000,0>a<9000,0>b<20000,0>c\n[00:11.00]<11000,0>下\n")
	check(t, lyric.WordCountAt(v2, 0) == 0, "逐字校验脏句丢掉")
	v3 := lyric.LrcFromText("[00:20.00]<40000,0>a<41000,0>b\n[00:21.00]<42000,0>下\n")
	check(t, lyric.WordCountAt(v3, 0) == 2 && int(v3.WtSec[0]) == 20, "逐字校验绝对基准")
	v4 := lyric.LrcFromText("[00:30.00]<480,0>a<4000,0>b\n[00:40.00]<40000,0>下\n")
	check(t, lyric.WordCountAt(v4, 0) == 2 && int(v4.WtSec[0]) == 30, "逐字校验行内相对")

	check(t, int(lyric.WordSung([]float64{10.0, 13.0}, []float64{10.5, 14.0}, 10.25, 2)*100.0) == 50, "字内过半")
	check(t, int(lyric.WordSung([]float64{10.0, 13.0}, []float64{10.5, 14.0}, 10.6, 2)*100.0) == 100, "字间空档不推进")
	check(t, int(lyric.WordSung([]float64{10.0, 13.0}, []float64{10.5, 14.0}, 13.5, 2)*100.0) == 150, "下一个字到点")
	check(t, int(lyric.WordSung([]float64{10.0, 13.0}, []float64{10.5, 14.0}, 99.0, 2)*100.0) == 200, "全过了整句")
	check(t, int(lyric.WordSung([]float64{10.0, 11.0}, []float64{-1.0, -1.0}, 10.5, 2)*100.0) == 50, "时长缺失退回下一个字")
	check(t, int(lyric.WordSung([]float64{10.0}, []float64{10.5}, 9.0, 1)*100.0) == 0, "还没到第一个字")
}

// ==================== fake-sound playback state machine tests ====================

func TestPlayLocalPauseResumeSeekVolume(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.mp3")
	writeFile(t, song, "x")

	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetList([]string{song})
	check(t, p.PlayIndex(0), "play_index(0) succeeds")
	check(t, p.Playing && p.Index == 0 && p.Err == "", "playing state set")
	s := b.last()
	check(t, s != nil && s.loadPath == song && s.loaded && s.playing, "fake sound loaded and playing")
	check(t, near(s.vol, 0.8), "effective volume applied (default 80%)")
	check(t, near(p.Duration(), 100) && near(p.Position(), 0) && near(p.Ratio(), 0), "duration/position/ratio initial")
	s.pos = 25
	check(t, near(p.Position(), 25) && near(p.Ratio(), 0.25), "position/ratio reflects sound")
	check(t, p.CanSeek(), "can_seek true when sound exists and index >=0")

	// toggle -> pause retains position; toggle -> resume plays from same position
	check(t, p.Toggle() && !p.Playing && !s.playing && near(s.pos, 25), "toggle pause keeps position")
	check(t, p.Toggle() && p.Playing && s.playing && near(p.Position(), 25), "toggle resume keeps position")
	// explicit Pause/Resume
	check(t, p.Pause() && !p.Playing && !s.playing, "Pause")
	check(t, !p.Pause(), "Pause returns false when already paused")
	check(t, p.Resume() && p.Playing && s.playing && near(p.Position(), 25), "Resume")
	check(t, p.Play() && p.Playing, "Play when already playing")
	p.Pause()
	check(t, p.Play() && p.Playing, "Play resumes")
}

func TestPlayLocalPauseResumeSeekVolumeRest(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.mp3")
	writeFile(t, song, "x")
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetList([]string{song})
	check(t, p.PlayIndex(0), "play_index(0)")
	s := b.last()
	s.pos = 25

	// Seek
	check(t, p.SeekSeconds(40.5) && near(s.pos, 40.5) && s.playing && p.Playing, "seek seconds")
	check(t, p.SeekRatio(0.5) && near(s.pos, 50), "seek ratio")
	check(t, p.Seek(-3) && near(s.pos, 0), "seek clamps negative to 0")
	check(t, p.SeekRatio(2.0) && near(s.pos, 100), "seek ratio clamps > 1")
	check(t, p.SeekRatio(-1.0) && near(s.pos, 0), "seek ratio clamps < 0")

	// Volume / mute
	p.SetVolume(1.5)
	check(t, near(p.Volume, 1) && near(s.vol, 1), "volume clamps to 1")
	p.SetVolume(-0.5)
	check(t, near(p.Volume, 0) && near(s.vol, 0), "volume clamps to 0")
	p.SetVolume(0.5)
	check(t, near(p.Volume, 0.5) && near(s.vol, 0.5) && near(p.EffectiveVolume(), 0.5), "volume 0.5")
	p.SetMuted(true)
	check(t, near(p.EffectiveVolume(), 0) && near(s.vol, 0), "muted effective volume 0")
	p.SetMuted(false)
	check(t, near(p.EffectiveVolume(), 0.5) && near(s.vol, 0.5), "unmuted effective volume restored")

	// State snapshot
	st := p.State()
	check(t, st.Index == 0 && st.Playing && st.LoopMode == LoopAll && near(st.Volume, 0.5) && st.Err == "",
		"State snapshot")
	p.Close()
	check(t, s.closed && p.Sound == nil && !p.Playing, "Close closes sound and clears state")
}

func TestQueuePlayLocalDoesNotStream(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "A - a.mp3")
	writeFile(t, song, "x")
	b := &fakeBackend{duration: 60}
	p := New(b.factory)
	p.SetQueue([]string{"A - a"}, []string{song}, []string{"A - a"}, dir)
	check(t, p.PlayIndex(0), "queue local play")
	check(t, p.Playing && !p.Streaming && !p.WantStream && p.Index == 0, "local queue entry plays directly")
	s := b.last()
	check(t, s != nil && s.loadPath == song && s.playing, "loaded local queue file")
	check(t, !p.PlayIndex(99), "queue out of range fails")
	check(t, p.Index == 0, "queue out of range keeps index")
	p.Close()
}

func TestAutoNextLoopModesAndStopAtEnd(t *testing.T) {
	list := []string{"a.mp3", "b.mp3", "c.mp3"}

	// LOOP_OFF: 0 -> 1 -> 2 -> stop
	b := &fakeBackend{duration: 10}
	p := New(b.factory)
	p.SetList(list)
	p.LoopMode = LoopOff
	check(t, p.PlayIndex(0), "play 0")
	check(t, p.CurrentName() == "a.mp3", "current a")
	b.last().pos = 10
	p.Tick()
	check(t, p.Index == 1 && p.Playing && p.EndedCount == 1 && p.CurrentName() == "b.mp3", "auto next to 1")
	b.last().pos = 10
	p.Tick()
	check(t, p.Index == 2 && p.Playing && p.EndedCount == 2 && p.CurrentName() == "c.mp3", "auto next to 2")
	b.last().pos = 10
	p.Tick()
	check(t, p.Index == 2 && !p.Playing && p.EndedCount == 3, "list end stops playing")
	check(t, len(b.sounds) == 3, "no extra sound created at list end")

	// LOOP_ALL: last -> 0
	b2 := &fakeBackend{duration: 10}
	p2 := New(b2.factory)
	p2.SetList(list)
	p2.LoopMode = LoopAll
	check(t, p2.PlayIndex(2), "play last")
	b2.last().pos = 10
	p2.Tick()
	check(t, p2.Index == 0 && p2.Playing && p2.EndedCount == 1, "LOOP_ALL wraps last -> 0")
	check(t, len(b2.sounds) == 2 && b2.last().loadPath == "a.mp3", "wrapped sound loaded a")

	// LOOP_ONE: replay same index
	b3 := &fakeBackend{duration: 10}
	p3 := New(b3.factory)
	p3.SetList(list)
	p3.LoopMode = LoopOne
	check(t, p3.PlayIndex(1), "play 1")
	b3.last().pos = 10
	p3.Tick()
	check(t, p3.Index == 1 && p3.Playing && p3.EndedCount == 1, "LOOP_ONE keeps index")
	check(t, len(b3.sounds) == 2 && b3.last().loadPath == "b.mp3", "LOOP_ONE reloads same track")

	// OnEnd direct
	b4 := &fakeBackend{duration: 10}
	p4 := New(b4.factory)
	p4.SetList(list)
	p4.LoopMode = LoopOff
	check(t, p4.PlayIndex(0), "play 0")
	check(t, p4.OnEnd() && p4.Index == 1 && p4.EndedCount == 1, "OnEnd advances")
	p4.Index = 2
	check(t, !p4.OnEnd() && !p4.Playing && p4.EndedCount == 2, "OnEnd stops at list end")
}

func TestStreamingPlayWaitResume(t *testing.T) {
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	part := "/tmp/@stream.part"
	p.SetQueue([]string{"A - a", "B - b"}, []string{"/no/such/A.mp3", ""}, []string{"A - a", "B - b"}, "/tmp")
	check(t, p.PlayIndex(1), "streaming play index")
	check(t, p.Streaming && p.Playing && p.WantStream && p.WantIndex == 1 && p.Index == 1, "wants stream request")
	check(t, len(b.sounds) == 0, "no sound created before stream file arrives")
	check(t, p.TakeStreamRequest() == 1 && p.TakeStreamRequest() == -1, "stream request taken once")
	check(t, p.Duration() == 0, "duration 0 before stream opens")
	check(t, p.Position() == p.ShadowPos, "position uses shadow before stream opens")

	p.BeginStream(part)
	check(t, p.StreamOpened && p.Playing && p.Err == "" && p.StreamBuiltBytes == p.StreamGot, "stream opened")
	check(t, len(b.sounds) == 1 && b.last().loadPath == part && b.last().playing, "first stream sound playing")
	check(t, near(p.Duration(), 100), "stream duration from header")
	check(t, near(p.BufRatio(), 1.0), "unknown total treated as 1.0")

	p.FeedBuffer(250, 1000)
	check(t, near(p.BufRatio(), 0.25) && near(p.AvailSeconds(), 25), "buf ratio and available seconds")
	check(t, p.SeekSeconds(50), "seek into unbuffered area succeeds into wait")
	check(t, p.Waiting && p.WaitForSeek && near(p.WaitPos, 50) && p.Playing, "waiting for buffered seek")
	check(t, near(p.Position(), 50) && !b.last().playing, "position returns waitPos and sound stopped")
	p.Tick()
	check(t, p.Waiting, "tick_wait with no new data keeps waiting")
	p.FeedBuffer(500, 1000)
	p.Tick()
	check(t, p.Waiting, "seek target still outside buffered range keeps waiting")
	p.FeedBuffer(750, 1000)
	p.Tick()
	check(t, !p.Waiting && p.StreamOpened && p.Playing, "resume after buffer catches up")
	check(t, len(b.sounds) == 2 && b.last().pos == 50 && b.last().playing, "new sound seeks to wait position")
	check(t, b.sounds[0].closed, "old sound closed after swap")

	// Playback reaches current downloaded boundary while not done -> wait (not next)
	b.last().pos = 100
	p.Tick()
	check(t, p.Waiting && !p.WaitForSeek && near(p.WaitPos, 100), "at downloaded boundary enters wait")
	p.FeedBuffer(1000, 1000)
	p.Tick()
	check(t, !p.Waiting && len(b.sounds) == 3 && b.last().pos == 100, "new data resumes at wait position")
}

func TestSeekDuringBufferedWaitCancelsOldTarget(t *testing.T) {
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, t.TempDir())
	check(t, p.PlayIndex(0), "streaming play")
	part := "/tmp/@A.part"
	p.BeginStream(part)
	check(t, p.StreamOpened && len(b.sounds) == 1, "stream opened")
	p.FeedBuffer(500, 1000)
	check(t, near(p.AvailSeconds(), 50), "half buffered")

	check(t, p.SeekSeconds(150), "seek beyond duration clamps")
	check(t, p.Waiting && p.WaitForSeek && near(p.WaitPos, 100), "clamped target waits at duration")
	check(t, p.SeekSeconds(80), "seek beyond buffer enters wait")
	check(t, p.Waiting && near(p.WaitPos, 80), "waiting for 80s")
	s0 := b.last()
	check(t, !s0.playing, "sound stopped while waiting")

	check(t, p.SeekSeconds(30), "seek within buffer while waiting")
	check(t, !p.Waiting && !p.WaitForSeek && near(p.WaitPos, 30), "old wait target cleared")
	check(t, near(s0.pos, 30) && s0.playing && p.Playing, "sound seeks and resumes at new target")

	p.FeedBuffer(750, 1000)
	p.Tick()
	check(t, !p.Waiting && len(b.sounds) == 1, "buffer growth must not rebuild to stale wait target")
	check(t, near(p.Position(), 30), "position stays at user seek target")
}

func TestStreamingDurationHintAndSeekBeyondSnapshot(t *testing.T) {
	b := &fakeBackend{duration: 30}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, t.TempDir())
	p.SetDurations([]float64{300})
	check(t, p.PlayIndex(0), "streaming play with hint")
	check(t, near(p.Duration(), 300), "duration uses expected full duration before open")
	p.BeginStream("/tmp/@A.mp3")
	check(t, near(p.Duration(), 300), "partial duration must not overwrite expected hint")
	check(t, near(p.StreamBuiltDur, 30), "built duration tracks partial decoder")
	p.FeedBuffer(500, 1000)
	check(t, near(p.AvailSeconds(), 150), "avail uses full duration * byte ratio")

	check(t, p.SeekSeconds(100), "seek within downloaded range rebuilds at target")
	check(t, len(b.sounds) == 2, "rebuilt sound when target beyond snapshot")
	check(t, near(b.last().pos, 100) && b.last().playing && p.Playing, "new sound seeks to target")
	check(t, near(p.StreamBuiltDur, 30), "built duration refreshed from reopened partial")
}

func TestResumeAtSeekFailureKeepsWaiting(t *testing.T) {
	b := &fakeBackend{duration: 100, seekErr: errors.New("short partial")}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, t.TempDir())
	check(t, p.PlayIndex(0), "streaming play")
	p.BeginStream("/tmp/@A.mp3")
	old := b.last()
	check(t, old != nil && p.StreamOpened, "partial opened")
	p.BeginWait(80, true)
	p.FeedBuffer(1000, 1000)
	p.Tick()
	check(t, p.Waiting && !p.StreamOpened, "failed seek keeps waiting")
	check(t, old != nil && !old.playing, "old sound stopped on seek failure")
	check(t, len(b.sounds) == 2 && b.sounds[1].closed && near(b.sounds[1].pos, 0),
		"failed new sound closed instead of playing from 0")
}

func TestStreamSwitchedThenFinishSingleRebuild(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "@A.mp3")
	final := filepath.Join(dir, "A.mp3")
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p.PlayIndex(0), "streaming play")
	p.BeginStream(part)
	p.FeedBuffer(1000, 1000)
	writeFile(t, final, "x")
	b.last().pos = 42
	pos := p.StreamPauseForRename()
	p.StreamSwitched(final, pos)
	check(t, len(b.sounds) == 2 && p.StreamOpened, "switched rebuilt final once")
	p.FinishStream(final)
	check(t, len(b.sounds) == 2, "finish must not rebuild final file a second time")
	check(t, p.StreamDone && p.StreamOpened && near(p.Position(), 42), "state after finish")
}

func TestResumeAfterEndRestartsCurrentTrack(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.mp3")
	bPath := filepath.Join(dir, "b.mp3")
	writeFile(t, a, "x")
	writeFile(t, bPath, "x")
	b := &fakeBackend{duration: 10}
	p := New(b.factory)
	p.SetQueue([]string{"A", "B"}, []string{a, bPath}, []string{"A", "B"}, dir)
	p.LoopMode = LoopOff
	check(t, p.PlayIndex(1), "play last")
	b.last().pos = 10
	p.Tick()
	check(t, !p.Playing && p.Index == 1 && p.EndedCount == 1 && len(b.sounds) == 1, "stops at list end")
	check(t, p.Play() && p.Playing && p.Index == 1, "play after end restarts current track")
	check(t, len(b.sounds) == 2 && b.last().playing && near(b.last().pos, 0), "reloaded current track from start")
}

func TestStreamingGrowthRebuildAndCompletion(t *testing.T) {
	dir := t.TempDir()
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p.PlayIndex(0), "streaming play")
	part := filepath.Join(dir, "@A.part")
	p.BeginStream(part)
	check(t, p.StreamOpened && len(b.sounds) == 1, "stream opened at 0 bytes")
	p.FeedBuffer(4000, 8000)
	check(t, near(p.BufRatio(), 0.5), "half downloaded")

	// Whole file downloaded but Sound was built at 4000 bytes -> rebuild, don't jump next.
	p.StreamDone = true
	p.FeedBuffer(8000, 8000)
	s0 := b.last()
	s0.pos = 100
	p.Tick()
	check(t, p.Index == 0 && p.Playing && p.EndedCount == 0, "old-end does not advance track")
	check(t, p.StreamBuiltBytes == 8000, "rebuilt sound snapshots downloaded bytes")
	check(t, len(b.sounds) == 2 && b.last().pos == 100 && b.sounds[0].closed, "rebuilt at old position")

	// Now bytes match and track is done -> real end applies loop rule.
	p.LoopMode = LoopOff
	b.last().pos = 100
	p.Tick()
	check(t, !p.Playing && p.Index == 0 && p.EndedCount == 1 && len(b.sounds) == 2, "true end stops with LOOP_OFF")
}

func TestFinishAndFailStream(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "@A.part")
	final := filepath.Join(dir, "A.mp3")

	// FinishStream while playing rebuilds using final path and records local.
	b := &fakeBackend{duration: 50}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p.PlayIndex(0), "play streaming")
	p.BeginStream(part)
	p.FeedBuffer(500, 1000)
	b.last().pos = 12
	p.FinishStream(final)
	check(t, p.StreamDone && p.QLocal[0] == final && p.StreamPath == final, "finish records local path")
	check(t, len(b.sounds) == 2 && b.last().loadPath == final && near(b.last().pos, 12), "finish rebuilds final file at old position")

	// FinishStream while waiting resumes immediately.
	b2 := &fakeBackend{duration: 50}
	p2 := New(b2.factory)
	p2.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p2.PlayIndex(0), "play streaming 2")
	p2.BeginStream(part)
	p2.FeedBuffer(250, 1000)
	p2.BeginWait(20, true)
	p2.FinishStream(final)
	check(t, !p2.Waiting && p2.StreamOpened && near(p2.Position(), 20), "finish while waiting resumes at waitPos")

	// FailStream with some bytes keeps playback state and tries to open existing part.
	b3 := &fakeBackend{duration: 30}
	p3 := New(b3.factory)
	p3.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p3.PlayIndex(0), "play streaming 3")
	p3.StreamGot = 400
	p3.StreamPath = part
	p3.ShadowPos = 7
	p3.Playing = true
	p3.StreamOpened = false
	p3.FailStream("net down")
	check(t, p3.Streaming && p3.StreamDone && !p3.Waiting && p3.StreamOpened && p3.Playing, "fail with bytes preserves playback")
	check(t, len(b3.sounds) == 1 && near(b3.last().pos, 7), "fail with bytes resumes at shadow position")

	// FailStream with bytes when reopen fails keeps waiting and error.
	b3b := &fakeBackend{duration: 30, loadErr: errors.New("cannot open")}
	p3b := New(b3b.factory)
	p3b.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p3b.PlayIndex(0), "play streaming 3b")
	p3b.StreamGot = 400
	p3b.StreamPath = part
	p3b.ShadowPos = 7
	p3b.Playing = true
	p3b.StreamOpened = false
	p3b.FailStream("net down")
	check(t, p3b.Err == "net down" && p3b.Streaming && p3b.StreamDone && p3b.Waiting && !p3b.StreamOpened,
		"fail with bytes and failed reopen keeps error and waits")

	// FailStream with zero bytes clears state and closes sound.
	b4 := &fakeBackend{duration: 30}
	p4 := New(b4.factory)
	p4.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p4.PlayIndex(0), "play streaming 4")
	p4.BeginStream(part)
	s4 := b4.last()
	p4.StreamGot = 0
	p4.Waiting = true
	p4.FailStream("no source")
	check(t, p4.Err == "no source" && !p4.Streaming && !p4.Waiting && !p4.Playing && p4.Sound == nil, "fail with no bytes clears state")
	check(t, s4.closed, "fail with no bytes closes sound")
}

func TestStreamRenameHooks(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "@A.part")
	final := filepath.Join(dir, "A.mp3")
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	check(t, p.PlayIndex(0), "play streaming")
	check(t, p.StreamPauseForRename() == -1.0, "nothing opened -> -1")
	p.BeginStream(part)
	s0 := b.last()
	s0.pos = 42
	check(t, near(p.StreamPauseForRename(), 42), "pause for rename returns current position")
	check(t, p.Sound == nil && !p.StreamOpened && s0.closed, "pause for rename closes sound and clears opened")
	p.StreamSwitched(final, 42)
	check(t, p.QLocal[0] == final && p.StreamDone && p.StreamPath == final, "switched records final path")
	check(t, len(b.sounds) == 2 && b.last().loadPath == final && near(b.last().pos, 42) && b.last().playing,
		"switched resumes final file at position")

	// Not streaming: still records local path.
	p2 := New(nil)
	p2.SetQueue([]string{"A"}, []string{""}, []string{"A"}, dir)
	p2.Index = 0
	p2.StreamSwitched(final, 10)
	check(t, p2.QLocal[0] == final && !p2.Streaming, "stream_switched records path even when not streaming")
	check(t, p2.StreamPauseForRename() == -1.0, "not streaming returns -1")
}

func TestStreamingAutoHealAndStreamOpenedGuard(t *testing.T) {
	part := "/tmp/@a.part"
	b := &fakeBackend{duration: 20}
	p := New(b.factory)
	p.SetQueue([]string{"A"}, []string{""}, []string{"A"}, "/tmp")
	check(t, p.PlayIndex(0), "play streaming")
	// Manually enter streaming opened state with sound but simulate sound gone.
	p.BeginStream(part)
	check(t, p.StreamOpened, "opened")
	p.StreamOpened = false
	p.StreamPath = part
	p.Playing = true
	p.ShadowPos = 5
	// Tick self-heals after 8 ticks by rebuilding at shadow position.
	for i := 0; i < autoHealTicks-1; i++ {
		p.Tick()
		check(t, !p.StreamOpened, "still healing before 8 ticks")
	}
	p.Tick()
	check(t, p.StreamOpened && len(b.sounds) == 2 && near(b.last().pos, 5), "self-heal rebuilds at shadow position")
}

func TestLyricsPlaybackStateAndSidecar(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mp3")
	lrc := filepath.Join(dir, "song.lrc")
	writeFile(t, song, "x")
	writeFile(t, lrc, "[ti:t]\n[00:00.00]一二三四\n[00:04.00]第二句\n[00:08.00]第三句\n")
	b := &fakeBackend{duration: 100}
	p := New(b.factory)
	p.Scan(dir)
	check(t, p.PlayIndex(0), "play scanned song")
	s := b.last()
	s.pos = 5
	check(t, p.LyricCount() == 3 && near(p.LyricTime(2), 8), "lyrics loaded")
	check(t, p.LyricIndex() == 1, "lyric index follows position")
	check(t, p.LyricTextAt(1) == "第二句", "lyric text at index")
	check(t, near(p.LyricProgress(), 0.25), "lyric progress within line")
	check(t, near(p.LyricSung(), 0.75), "linear fallback sung progress (3 chars * 0.25)")
	p.LrcShift = 1.0
	check(t, near(p.LyricPos(), 4.0) && near(p.LyricProgress(), 0.0), "lyric shift applied")
	p.LrcShift = 0

	lines := p.LyricLines()
	check(t, len(lines) == 3 && lines[0] == "一二三四", "lyric lines returns texts")

	// Sidecar .lrcx preference + word-level sung progress.
	dir2 := t.TempDir()
	song2 := filepath.Join(dir2, "w.mp3")
	writeFile(t, song2, "x")
	writeFile(t, filepath.Join(dir2, "w.lrc"), "[00:10.00]歌词\n")
	writeFile(t, filepath.Join(dir2, "w.lrcx"), "[00:10.00]<10500,9500>你<11000,10000>好\n")
	b2 := &fakeBackend{duration: 100}
	p2 := New(b2.factory)
	p2.Scan(dir2)
	check(t, p2.PlayIndex(0), "play sidecar song")
	b2.last().pos = 10.25
	check(t, p2.LyricWordCount() == 2, "lrcx sidecar preferred")
	check(t, p2.LyricTextAt(0) == "你好", "sidecar text parsed")
	check(t, near(p2.LyricSung(), 0.5), "word-level sung progress")
	check(t, p2.LyricUntimed() == false, "timed lyric not untimed")

	// Untimed plain lyric state.
	dir3 := t.TempDir()
	writeFile(t, filepath.Join(dir3, "p.mp3"), "x")
	writeFile(t, filepath.Join(dir3, "p.lrc"), "就是一行普通文字\n")
	p3 := New(nil)
	p3.Scan(dir3)
	check(t, p3.LyricUntimed() && p3.LyricCount() == 1 && p3.LyricIndex() == -1, "plain lyric untimed")
}

func TestEmptyLyricLinesPlaceholder(t *testing.T) {
	p := New(nil)
	lines := p.LyricLines()
	check(t, len(lines) == 1 && lines[0] != "", "empty lyrics returns placeholder line")
}
