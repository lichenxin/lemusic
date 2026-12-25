package thirdparty

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lichenxin/lemusic/internal/urlutil"
)

const rawQinglvaiOK = `{"code":0,"message":"ok","data":{"song":{"id":2668397359,` +
	`"url":"https://m801.music.126.net/20261008174426/948104232c4c0b74ca17c143af3ec2a7/jdymusic/obj/wo3DlMOGwrbDjj7DisKw/58258119146/44de/a085/f8fb/e5be6d5e6bdabde1ee2c420a72ed35e2.flac?vuutv=7dLWmwwCnDDMnAhc+4eMeq2TGbBh4v5oP1HmNhhyIcC+FIBo/DhRmCua",` +
	`"br":3511167,"size":118834452}}}`

const rawQinglvaiQuota = `{"code":42903,"message":"游客每日最多试听 3 首，注册登录可解锁更多次数","data":null,"request_id":"da4cad9f5b7b0e3308916f6a65a48f1e"}`

const rawQinglvaiBadLevel = `{"code":40012,"message":"当前音源不支持所选音质","data":null,"request_id":"170e5b544939eae4b4c735f6b92876d6"}`

const rawVkeysOK = `{"code":0,"message":"访问成功","data":{"songID":97773,"songMID":"0039MnYb0qxYhV","kbps":"5549kbps",` +
	`"link":"https://i.y.qq.com/v8/playsong.html?songmid=0039MnYb0qxYhV&type=0",` +
	`"url":"http://ws.stream.qqmusic.qq.com/AI00001diEF43yBtZk.flac?guid=0&vkey=D33544B21249B3EED1722BA5B30EE606508CDBD49E7A65DAF11A787AA4CA1019B8473280A64FADE3E01A91305646918F2F27D23811EC0936__v21e2a1605&uin=1152921505349757380&fromtag=119724"},` +
	`"time":"2026-10-08 17:20:07","pid":307,"tips":"欢迎使用落月API-V3"}`

const rawHaitangwWY = `{"code":200,"msg":"解析成功","data":{"rid":"2668397359","name":"晴天 (原唱 周杰伦)","artist":"RyaVocal","quality":"超清母带",` +
	`"size":"10.33 MB","url":"https://iot202.music.126.net/Yml6PWlvdCZjaGFubmVsPW5ldGVhc2Umc2NlbmU9YW5kcmNhcg/20261008174547/59b22f51443468627cff0e59e4d457cd/jdymusic/obj/wo3DlMOGwrbDjj7DisKw/57805176072/bd3c/9ae5/2741/39c5dfb981f46982085157a170b08ed4.mp3"}}`

const rawHaitangwNone = `{"code":200,"msg":"解析成功","data":{"url":"None"}}`

const rawHaitangwErr = `{"code":201,"msg":"error"}`

func TestURLRecipes(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "qinglvai 整串",
			got:  QinglvaiURL("2668397359", "jymaster"),
			want: "https://music.qinglvai.top/api/index.php?route=/music/url&id=2668397359&level=jymaster&use=play&source=netease",
		},
		{
			name: "vkeys 整串",
			got:  VkeysURL("0039MnYb0qxYhV", 14),
			want: "https://api.vkeys.cn/music/tencent/song/link?mid=0039MnYb0qxYhV&quality=14",
		},
		{
			name: "baka meting 整串",
			got:  BakaMetingURL("kugou", "d667bc5ee93f201126697cb3ba745006", "2000"),
			want: "https://api.baka.plus/meting/?server=kugou&type=url&id=d667bc5ee93f201126697cb3ba745006&br=2000",
		},
		{
			name: "haitangw 网易整串",
			got:  HaitangwWYURL("2668397359", "jymaster"),
			want: "https://musicapi.haitangw.net/music/wy.php?id=2668397359&level=jymaster&type=json",
		},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
	if !strings.HasPrefix(QinglvaiURL("1", "hires"), "https://") || !strings.HasPrefix(BakaMetingURL("kugou", "1", "2000"), "https://") {
		t.Error("三个接口都在 https 上（除 QQ 直链本身是 http）")
	}
	if UserAgent() == "" {
		t.Error("UserAgent 不能为空")
	}
}

func TestLevelOrder(t *testing.T) {
	if NETEASE_LEVELS[0] != "jymaster" {
		t.Errorf("网易档位首档 = %q，want jymaster（最高档不是 999）", NETEASE_LEVELS[0])
	}
	if len(NETEASE_LEVELS) != 5 {
		t.Errorf("网易档位共 %d 档，want 5", len(NETEASE_LEVELS))
	}
	wantLevels := []string{"jymaster", "hires", "lossless", "exhigh", "standard"}
	for i, want := range wantLevels {
		if NETEASE_LEVELS[i] != want {
			t.Errorf("NETEASE_LEVELS[%d] = %q, want %q", i, NETEASE_LEVELS[i], want)
		}
	}
	wantQualities := []int{14, 13, 12, 11, 10, 9}
	if len(QQ_QUALITIES) != len(wantQualities) {
		t.Errorf("QQ_QUALITIES 长度 = %d, want %d", len(QQ_QUALITIES), len(wantQualities))
	}
	for i, want := range wantQualities {
		if i < len(QQ_QUALITIES) && QQ_QUALITIES[i] != want {
			t.Errorf("QQ_QUALITIES[%d] = %d, want %d", i, QQ_QUALITIES[i], want)
		}
	}
	if KUGOU_BRS[0] != "2000" {
		t.Errorf("酷狗 br 首档 = %q, want 2000", KUGOU_BRS[0])
	}
	wantBrs := []string{"2000", "999000"}
	for i, want := range wantBrs {
		if i >= len(KUGOU_BRS) || KUGOU_BRS[i] != want {
			t.Errorf("KUGOU_BRS[%d] = %q, want %q", i, KUGOU_BRS[i], want)
		}
	}
}

func TestParseQinglvai(t *testing.T) {
	ok := ParseQinglvai(rawQinglvaiOK)
	if len(ok) != 3 {
		t.Fatalf("qinglvai 正常响应能解出 3 项，got %v", ok)
	}
	if urlutil.ExtFromURL(ok[0]) != "flac" {
		t.Errorf("直链是 flac（按后缀判，不信标签），got %q", ok[0])
	}
	if ok[1] != "118834452" {
		t.Errorf("体积 = 接口自报字节数，got %q", ok[1])
	}
	if ok[2] != "0" {
		t.Errorf("业务码 = 0，got %q", ok[2])
	}

	quota := ParseQinglvai(rawQinglvaiQuota)
	if len(quota) != 3 || quota[2] != "42903" {
		t.Errorf("配额用尽 -> 业务码 42903，got %v", quota)
	}
	if len(quota) == 3 && quota[0] != "" {
		t.Errorf("业务码非 0 时直链位应为空串，got %q", quota[0])
	}

	bad := ParseQinglvai(rawQinglvaiBadLevel)
	if len(bad) != 3 || bad[2] != "40012" {
		t.Errorf("档位名不对 -> 业务码 40012，got %v", bad)
	}
	if got := ParseQinglvai("不是 json"); len(got) != 0 {
		t.Errorf("非 JSON -> 空数组，got %v", got)
	}
	if got := ParseQinglvai(""); len(got) != 0 {
		t.Errorf("空串 -> 空数组，got %v", got)
	}
	if got := ParseQinglvai(`{"code":0,"data":{"song":{"url":"None","size":0}}}`); len(got) != 0 {
		t.Errorf("直链非 http -> 空数组，got %v", got)
	}
}

func TestParseVkeys(t *testing.T) {
	vk := ParseVkeys(rawVkeysOK)
	if urlutil.ExtFromURL(vk) != "flac" {
		t.Errorf("vkeys 直链是 flac，got %q", vk)
	}
	if !strings.Contains(vk, "ws.stream.qqmusic.qq.com") {
		t.Errorf("vkeys 直链指向 qqmusic 的 CDN，got %q", vk)
	}
	if got := ParseVkeys("{}"); got != "" {
		t.Errorf("vkeys 空对象 -> 空串，got %q", got)
	}
	if got := ParseVkeys("<html>"); got != "" {
		t.Errorf("vkeys 非 JSON -> 空串，got %q", got)
	}
}

func TestParseHaitangw(t *testing.T) {
	ht := ParseHaitangw(rawHaitangwWY)
	if ht == "" {
		t.Error("haitangw 直链拿得到")
	}
	if urlutil.ExtFromURL(ht) != "mp3" {
		t.Errorf("haitangw 降档如实回填成 mp3（不信 quality 标签），got %q", ht)
	}
	if got := ParseHaitangw(rawHaitangwNone); got != "" {
		t.Errorf("haitangw 的 \"None\" 占位 -> 空串，got %q", got)
	}
	if got := ParseHaitangw(rawHaitangwErr); got != "" {
		t.Errorf("haitangw 出错码 -> 空串，got %q", got)
	}
}

func TestTotalFromRange(t *testing.T) {
	cases := []struct {
		cr   string
		want int
	}{
		{"", -1},
		{"bytes 0-0/186980254", 186980254},
		{"bytes 0-0/ 123 ", 123},
		{"bytes 0-0/*", -1},
		{"bytes 0-0/", -1},
		{"bytes 0-0/12x", -1},
		{"bytes 0-0", -1},
	}
	for _, c := range cases {
		if got := TotalFromRange(c.cr); got != c.want {
			t.Errorf("TotalFromRange(%q) = %d, want %d", c.cr, got, c.want)
		}
	}
}

func TestResolveURLCacheSingleflightAndLazySize(t *testing.T) {
	origFetch, origProbe := fetchText, probeLen
	defer func() {
		fetchText, probeLen = origFetch, origProbe
		clearResolveCache()
	}()
	clearResolveCache()

	var fetches int32
	fetchText = func(ctx context.Context, url string) (string, int, error) {
		atomic.AddInt32(&fetches, 1)
		time.Sleep(30 * time.Millisecond)
		return `{"code":0,"data":{"url":"http://x/a.flac"}}`, 200, nil
	}
	var probes int32
	probeLen = func(ctx context.Context, u string) int {
		atomic.AddInt32(&probes, 1)
		return 1234
	}

	res, ok := ResolveURL(context.Background(), "qq", "mid1")
	if !ok || res.URL != "http://x/a.flac" || res.Ext != "flac" || res.Size != 0 {
		t.Fatalf("ResolveURL = (%+v, %v)", res, ok)
	}
	if probes != 0 {
		t.Fatalf("ResolveURL must not probe size, probes=%d", probes)
	}
	if _, ok := ResolveURL(context.Background(), "qq", "mid1"); !ok {
		t.Fatal("cached ResolveURL failed")
	}
	if fetches != 1 {
		t.Fatalf("cache miss: fetches=%d, want 1", fetches)
	}

	res2, ok := Resolve(context.Background(), "qq", "mid1")
	if !ok || res2.Size != 1234 || probes != 1 {
		t.Fatalf("Resolve size = (%+v, %v), probes=%d", res2, ok, probes)
	}
	if fetches != 1 {
		t.Fatalf("Resolve refetched URL: fetches=%d", fetches)
	}

	atomic.StoreInt32(&fetches, 0)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, ok := ResolveURL(context.Background(), "qq", "mid2")
			if !ok || r.URL != "http://x/a.flac" {
				t.Errorf("singleflight ResolveURL = (%+v, %v)", r, ok)
			}
		}()
	}
	wg.Wait()
	if fetches != 1 {
		t.Fatalf("singleflight fetches = %d, want 1", fetches)
	}

	ClearCache("qq", "mid1")
	if _, ok := ResolveURL(context.Background(), "qq", "mid1"); !ok {
		t.Fatal("ResolveURL after clear failed")
	}
	if fetches != 2 {
		t.Fatalf("after clear fetches = %d, want 2", fetches)
	}
}

func TestResolveOfflineGuards(t *testing.T) {
	if _, ok := Resolve(context.Background(), "netease", ""); ok {
		t.Error("空 songid 应返回 false")
	}
	if _, ok := Resolve(context.Background(), "unknown", "123"); ok {
		t.Error("未知 src 应返回 false")
	}
}
