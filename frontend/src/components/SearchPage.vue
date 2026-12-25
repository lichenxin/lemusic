<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  Search,
  Download,
  Play,
  ArrowDownToLine,
  MicVocal,
  Copy,
  FolderSearch,
  FolderOpen,
  AudioLines,
  Disc3,
  LoaderCircle,
  X,
  ListFilter,
  ArrowLeft,
  RefreshCw,
  FileAudio,
  ChevronLeft,
  ChevronRight,
  MoreHorizontal,
} from 'lucide-vue-next'
import {
  state,
  doSearch,
  cancelSearch,
  toggleSource,
  toggleSelect,
  selectAll,
  selectNone,
  downloadChecked,
  downloadOne,
  playFromRow,
  pickDir,
  persistSettings,
  rowMatchesFilter,
  outDir,
  setStatus,
  fmtTime,
  activeSourceIds,
  downloadLyricOnly,
  findLocalFor,
  reveal,
  copyText,
  openLocalDir,
  enterLocalPlay,
  refreshLocalDir,
  backToSearchView,
  playLocalTrack,
  localRowMatches,
} from '../state'
import type { SongRow } from '../../bindings/github.com/lichenxin/lemusic/internal/model'

const sourceName = computed(() => {
  const m: Record<string, string> = {}
  for (const s of state.sources) m[s.id] = s.name
  return m
})

const filtered = computed(() => {
  const out: { row: SongRow; idx: number }[] = []
  state.rows.forEach((row, idx) => {
    if (rowMatchesFilter(row, state.filter)) out.push({ row, idx })
  })
  return out
})

const filteredLocal = computed(() => {
  const out: { file: (typeof state.localTracks)[number]; idx: number }[] = []
  state.localTracks.forEach((file, idx) => {
    if (localRowMatches(file, state.localFilter)) out.push({ file, idx })
  })
  return out
})

const LOCAL_PAGE_SIZE = 200
const localPage = ref(1)
const localTotalPages = computed(() => Math.max(1, Math.ceil(filteredLocal.value.length / LOCAL_PAGE_SIZE)))
const pagedLocal = computed(() => {
  const start = (localPage.value - 1) * LOCAL_PAGE_SIZE
  return filteredLocal.value.slice(start, start + LOCAL_PAGE_SIZE)
})

watch(
  () => state.localDir,
  () => {
    localPage.value = 1
  },
)
watch(
  () => state.localFilter,
  () => {
    localPage.value = 1
  },
)
watch(localTotalPages, (max) => {
  if (localPage.value > max) localPage.value = max
})

const selectedCount = computed(() => state.selected.length)

function isChecked(idx: number) {
  return state.selected.includes(idx)
}

async function onPickDir() {
  const dir = await pickDir()
  if (dir) {
    if (state.settings) {
      state.settings.outdir = dir
      await persistSettings()
    }
    setStatus('输出目录：' + dir)
  }
}

function onLyricToggle(e: Event) {
  if (state.settings) {
    state.settings.lyric = (e.target as HTMLInputElement).checked
    persistSettings()
  }
}

function onRowDoubleClick(idx: number) {
  playFromRow(idx)
}

function parseSecs(dur: string): number {
  const n = Number(dur)
  if (!Number.isFinite(n) || n <= 0) return 0
  return n
}

function durText(dur: string): string {
  const s = parseSecs(dur)
  return s > 0 ? fmtTime(s) : ''
}

function sizeText(n: number): string {
  if (n <= 0) return '0 KB'
  if (n >= 1073741824) return (n / 1073741824).toFixed(2) + ' GB'
  if (n >= 1048576) return (n / 1048576).toFixed(2) + ' MB'
  return Math.round(n / 1024) + ' KB'
}

function stamp(sec: number): string {
  if (!sec) return ''
  const d = new Date(sec * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function isLocalPlaying(idx: number, file: { path: string }): boolean {
  return (
    state.player.queueLocalOnly &&
    state.player.index === idx &&
    (state.player.locals?.[idx] ?? '') === file.path
  )
}

function isSearchPlaying(idx: number, row: SongRow): boolean {
  if (state.player.queueLocalOnly) return false
  const label = `${row.name} - ${row.artist}`
  if (state.player.name) return state.player.name === label
  return state.player.index === idx && (state.player.queue?.[idx] ?? '') === label
}

const menu = ref<{ x: number; y: number; idx: number } | null>(null)
let menuOpenedAt = 0
let pressTimer: number | undefined
let pressStart = { x: 0, y: 0, idx: -1 }
let longPressFired = false
let suppressClickUntil = 0

function showMenu(x: number, y: number, idx: number) {
  menu.value = { x, y, idx }
  menuOpenedAt = Date.now()
}

function onContextMenu(e: MouseEvent, idx: number) {
  showMenu(e.clientX, e.clientY, idx)
}

function openMenuForRow(e: MouseEvent, idx: number) {
  const x = e.clientX || window.innerWidth - 16
  const y = e.clientY || window.innerHeight - 16
  showMenu(x, y, idx)
}

function onRowPointerDown(e: PointerEvent, idx: number) {
  if (e.pointerType === 'mouse') return
  const target = e.target as HTMLElement | null
  if (target?.closest('button, input, label, a')) return
  pressStart = { x: e.clientX, y: e.clientY, idx }
  longPressFired = false
  window.clearTimeout(pressTimer)
  pressTimer = window.setTimeout(() => {
    longPressFired = true
    showMenu(pressStart.x, pressStart.y, pressStart.idx)
  }, 480)
}

function cancelLongPress() {
  window.clearTimeout(pressTimer)
  pressTimer = undefined
  if (longPressFired) {
    longPressFired = false
    suppressClickUntil = Date.now() + 400
  }
}

function onRowPointerMove(e: PointerEvent) {
  if (Math.abs(e.clientX - pressStart.x) > 10 || Math.abs(e.clientY - pressStart.y) > 10) {
    cancelLongPress()
  }
}

function closeMenu() {
  menu.value = null
}

function onWindowClick() {
  if (Date.now() - menuOpenedAt < 350) return
  if (Date.now() < suppressClickUntil) return
  menu.value = null
}

async function menuRevealLocal() {
  const m = menu.value
  closeMenu()
  if (!m) return
  const row = state.rows[m.idx]
  const p = await findLocalFor(row)
  if (p) reveal(p)
  else setStatus('本地还没有这首歌')
}

onMounted(() => window.addEventListener('click', onWindowClick))
onUnmounted(() => window.removeEventListener('click', onWindowClick))
</script>

<template>
  <section class="search-page">
    <div v-if="state.viewMode === 'search'" class="toolbar-card">
      <div class="search-row">
        <div class="search-box">
          <Search :size="18" :stroke-width="1.9" class="search-icon" />
          <input
            v-model="state.keyword"
            class="kw"
            placeholder="搜索歌名 / 歌手 / 专辑…（回车搜索）"
            @keyup.enter="doSearch"
          />
        </div>
        <button class="btn primary search-btn" :disabled="state.searching" @click="doSearch">
          <LoaderCircle v-if="state.searching" :size="16" class="spin" />
          <Search v-else :size="16" :stroke-width="2" />
          {{ state.searching ? '搜索中…' : '搜索' }}
        </button>
        <button v-if="state.searching" class="btn" @click="cancelSearch">
          <X :size="15" />
          取消
        </button>
      </div>

      <div class="source-row">
        <span class="label">音源</span>
        <div class="src-chips">
          <label
            v-for="s in state.sources.filter((x) => x.enabled)"
            :key="s.id"
            class="src-chip"
            :class="{ on: activeSourceIds().includes(s.id) }"
            :title="s.desc"
          >
            <input type="checkbox" :checked="activeSourceIds().includes(s.id)" @change="toggleSource(s.id)" />
            <span>{{ s.name }}</span>
          </label>
        </div>
        <span class="spacer"></span>
        <div class="filter-box">
          <ListFilter :size="15" :stroke-width="1.9" />
          <input v-model="state.filter" class="filter" placeholder="筛选：歌名/歌手/专辑，支持 歌手:xxx" />
        </div>
      </div>

      <div class="action-row">
        <button class="btn primary" :disabled="state.selected.length === 0 || state.downloadRunning" @click="downloadChecked">
          <Download :size="16" />
          下载勾选（{{ selectedCount }}）
        </button>
        <button class="btn ghost" @click="selectAll">全选</button>
        <button class="btn ghost" @click="selectNone">全不选</button>
        <span class="spacer"></span>
        <label class="chk">
          <input type="checkbox" :checked="state.settings?.lyric ?? true" @change="onLyricToggle" />
          <span>同时下载歌词</span>
        </label>
        <span class="divider"></span>
        <span class="label">下载目录</span>
        <input class="dir" :value="outDir()" readonly />
        <button class="btn" @click="onPickDir">
          <FolderOpen :size="16" />
          选择目录
        </button>
        <button class="btn" title="进入本地播放列表" @click="enterLocalPlay">
          <FolderOpen :size="16" />
          本地播放
        </button>
      </div>
    </div>

    <div v-else class="toolbar-card local-toolbar">
      <div class="local-bar">
        <button class="btn" @click="backToSearchView"><ArrowLeft :size="15" /> 返回搜索</button>
        <button class="btn primary" @click="openLocalDir"><FolderOpen :size="15" /> 更换目录</button>
        <div class="local-dir" :title="state.localDir">
          <FolderOpen :size="14" />
          <span>{{ state.localDir }}</span>
        </div>
        <span class="local-count">共 {{ state.localTracks.length }} 首</span>
        <span class="spacer"></span>
        <button class="btn" :disabled="state.localLoading" @click="refreshLocalDir">
          <RefreshCw :size="15" :class="{ spin: state.localLoading }" />
          刷新
        </button>
      </div>
      <div class="source-row">
        <div class="filter-box local-filter">
          <ListFilter :size="15" :stroke-width="1.9" />
          <input v-model="state.localFilter" class="filter" placeholder="筛选：歌名/歌手/文件名，支持 歌手:xxx" />
        </div>
        <span class="spacer"></span>
        <span class="faint local-hint">
          {{ state.settings?.localrecursive === false ? '仅当前目录' : '递归扫描子目录' }} · 支持 mp3 / flac / wav / ogg
        </span>
      </div>
    </div>

    <div class="table-wrap">
      <table v-if="state.viewMode === 'search'" class="results">
        <thead>
          <tr>
            <th class="col-chk"></th>
            <th class="col-name">歌名</th>
            <th class="col-artist">歌手</th>
            <th class="col-album">专辑</th>
            <th class="col-dur">时长</th>
            <th class="col-ext">格式</th>
            <th class="col-size">大小</th>
            <th class="col-src">来源</th>
            <th class="col-act">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="{ row, idx } in filtered"
            :key="state.rowKeys[idx] ?? idx"
            :class="{ 'row-checked': isChecked(idx), 'row-playing': isSearchPlaying(idx, row) }"
            @dblclick="onRowDoubleClick(idx)"
            @contextmenu.prevent="onContextMenu($event, idx)"
            @pointerdown="onRowPointerDown($event, idx)"
            @pointerup="cancelLongPress"
            @pointercancel="cancelLongPress"
            @pointerleave="cancelLongPress"
            @pointermove="onRowPointerMove"
          >
            <td class="col-chk" data-label="">
              <input type="checkbox" :checked="isChecked(idx)" @change="toggleSelect(idx)" />
            </td>
            <td class="col-name" data-label="歌名" :title="row.name">
              <span class="name-cell">
                <AudioLines v-if="isSearchPlaying(idx, row)" :size="15" class="playing-mark" />
                <span class="name-text">{{ row.name }}</span>
              </span>
            </td>
            <td class="col-artist" data-label="歌手" :title="row.artist">{{ row.artist }}</td>
            <td class="col-album" data-label="专辑" :title="row.album">{{ row.album }}</td>
            <td class="col-dur" data-label="时长">{{ durText(row.duration) }}</td>
            <td class="col-ext" data-label="格式">
              <span class="tag" :class="'ext-' + (row.ext || 'none')">{{ row.ext || '-' }}</span>
            </td>
            <td class="col-size" data-label="大小">{{ row.sizeText || '-' }}</td>
            <td class="col-src" data-label="来源">{{ sourceName[row.src || 'kuwo'] || row.src || '酷我' }}</td>
            <td class="col-act">
              <button class="icon-btn act-btn" title="播放 / 边下边播" @click.stop="playFromRow(idx)">
                <Play :size="16" :stroke-width="2" />
                <span class="act-label">播放</span>
              </button>
              <button class="icon-btn act-btn" title="下载这一首" @click.stop="downloadOne(row)">
                <ArrowDownToLine :size="16" :stroke-width="2" />
                <span class="act-label">下载</span>
              </button>
              <button class="icon-btn act-btn more-btn" title="更多操作" @click.stop="openMenuForRow($event, idx)">
                <MoreHorizontal :size="16" :stroke-width="2" />
                <span class="act-label">更多</span>
              </button>
            </td>
          </tr>
          <tr v-if="filtered.length === 0" class="empty-row">
            <td colspan="9" class="empty">
              <div class="empty-inner">
                <LoaderCircle v-if="state.searching" :size="30" class="spin empty-icon" />
                <Disc3 v-else :size="30" class="empty-icon" />
                <span>
                  {{
                    state.searching
                      ? '正在搜索各音源…'
                      : state.rows.length
                        ? '没有匹配筛选条件的歌'
                        : '输入关键词回车搜索音乐，或勾选后下载 / 播放'
                  }}
                </span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>

      <table v-else class="results local-table">
        <thead>
          <tr>
            <th class="col-idx">#</th>
            <th class="col-name">歌名</th>
            <th class="col-artist">歌手</th>
            <th class="col-ext">格式</th>
            <th class="col-size">大小</th>
            <th class="col-lyric">歌词</th>
            <th class="col-time">修改时间</th>
            <th class="col-act">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="{ file, idx } in pagedLocal"
            :key="file.path"
            :class="{ 'row-playing': isLocalPlaying(idx, file) }"
            :title="file.path"
            @dblclick="playLocalTrack(idx)"
          >
            <td class="col-idx" data-label="序号">{{ idx + 1 }}</td>
            <td class="col-name" data-label="歌名" :title="file.title || file.name">
              <span class="name-cell">
                <AudioLines v-if="isLocalPlaying(idx, file)" :size="15" class="playing-mark" />
                <span class="name-text">{{ file.title || file.name }}</span>
              </span>
            </td>
            <td class="col-artist" data-label="歌手" :title="file.artist">{{ file.artist || '—' }}</td>
            <td class="col-ext" data-label="格式">
              <span class="tag" :class="'ext-' + (file.ext || 'none')">{{ file.ext || '-' }}</span>
            </td>
            <td class="col-size" data-label="大小">{{ sizeText(file.size) }}</td>
            <td class="col-lyric" data-label="歌词">
              <span class="tag" :class="file.hasLyric ? 'tag-lyric' : ''">{{ file.hasLyric ? '有' : '-' }}</span>
            </td>
            <td class="col-time" data-label="修改时间">{{ stamp(file.modTime) }}</td>
            <td class="col-act">
              <button class="icon-btn act-btn" title="播放（从这首起播）" @click.stop="playLocalTrack(idx)">
                <Play :size="16" :stroke-width="2" />
                <span class="act-label">播放</span>
              </button>
              <button class="icon-btn act-btn" title="在文件夹中显示" @click.stop="reveal(file.path)">
                <FolderSearch :size="16" :stroke-width="2" />
                <span class="act-label">定位</span>
              </button>
            </td>
          </tr>
          <tr v-if="filteredLocal.length === 0" class="empty-row">
            <td colspan="8" class="empty">
              <div class="empty-inner">
                <LoaderCircle v-if="state.localLoading" :size="30" class="spin empty-icon" />
                <FileAudio v-else :size="30" class="empty-icon" />
                <span>
                  {{
                    state.localLoading
                      ? '正在扫描目录…'
                      : state.localTracks.length
                        ? '没有匹配筛选条件的文件'
                        : '目录里没有可播放的音频文件（支持 mp3 / flac / wav / ogg）'
                  }}
                </span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="state.viewMode === 'local' && filteredLocal.length > LOCAL_PAGE_SIZE" class="local-pager">
      <button class="btn sm" :disabled="localPage <= 1" @click="localPage--">
        <ChevronLeft :size="14" /> 上一页
      </button>
      <span class="pager-info">第 {{ localPage }} / {{ localTotalPages }} 页（每页 {{ LOCAL_PAGE_SIZE }} 首）</span>
      <button class="btn sm" :disabled="localPage >= localTotalPages" @click="localPage++">
        下一页 <ChevronRight :size="14" />
      </button>
    </div>

    <div
      v-if="menu && state.viewMode === 'search'"
      class="ctx-menu"
      :style="{ left: menu.x + 'px', top: menu.y + 'px' }"
      @click.stop
    >
      <button class="ctx-item" @click="closeMenu(); playFromRow(menu!.idx)">
        <Play :size="15" /><span>播放 / 边下边播</span>
      </button>
      <button class="ctx-item" @click="closeMenu(); downloadOne(state.rows[menu!.idx])">
        <ArrowDownToLine :size="15" /><span>下载这一首</span>
      </button>
      <button class="ctx-item" @click="closeMenu(); downloadLyricOnly([state.rows[menu!.idx]])">
        <MicVocal :size="15" /><span>只下歌词</span>
      </button>
      <div class="ctx-sep"></div>
      <button
        class="ctx-item"
        @click="closeMenu(); copyText(state.rows[menu!.idx].name + ' - ' + state.rows[menu!.idx].artist)"
      >
        <Copy :size="15" /><span>复制歌名 - 歌手</span>
      </button>
      <button class="ctx-item" @click="menuRevealLocal">
        <FolderSearch :size="15" /><span>在文件夹中显示</span>
      </button>
    </div>

    <div class="status-bar">
      <span class="status-text">{{ state.status }}</span>
      <span class="spacer"></span>
      <span v-if="state.searching" class="muted search-live">
        <LoaderCircle :size="13" class="spin" />
        {{ state.searchMsgs.join('  ·  ') || '搜索中…' }}
      </span>
      <span v-else-if="state.viewMode === 'local'" class="faint">
        {{ filteredLocal.length }} / {{ state.localTracks.length }} 首
      </span>
      <span v-else-if="state.rows.length" class="faint">
        共 {{ state.rows.length }} 首
      </span>
    </div>
  </section>
</template>

<style scoped>
.search-page {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  padding: 0.75rem 1rem 0.5rem;
}
.toolbar-card {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  padding: 0.82rem 0.95rem;
  background: linear-gradient(180deg, rgba(25, 29, 42, 0.86), rgba(19, 22, 32, 0.82));
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm), 0 0 0 1px rgba(255, 255, 255, 0.02) inset;
}
.search-row, .source-row, .action-row { display: flex; align-items: center; gap: 0.55rem; }
.search-row { gap: 0.6rem; }
.spacer { flex: 1; }
.search-box {
  flex: 1;
  min-width: 12rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0 0.75rem;
  background: var(--bg-input);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  transition: border-color 0.15s var(--ease), box-shadow 0.15s var(--ease), background 0.15s var(--ease);
}
.search-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 0.2rem var(--accent-soft);
  background: rgba(18, 23, 36, 0.96);
}
.search-icon { color: var(--text-faint); flex-shrink: 0; }
.search-box .kw {
  flex: 1;
  min-width: 6rem;
  background: transparent;
  border: none;
  box-shadow: none;
  padding: 0.58rem 0;
  font-size: 1rem;
}
.search-box .kw:focus { border: none; box-shadow: none; background: transparent; }
.search-btn { min-width: 5.6rem; }

.source-row { flex-wrap: wrap; }
.src-chips {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  flex-wrap: wrap;
  min-width: 0;
}
.src-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.32rem;
  padding: 0.24rem 0.68rem;
  border-radius: 2rem;
  border: 1px solid var(--border);
  background: rgba(20, 24, 35, 0.7);
  color: var(--text-dim);
  font-size: 0.86rem;
  cursor: pointer;
  transition: all 0.15s var(--ease);
  user-select: none;
}
.src-chip input { position: absolute; opacity: 0; width: 0; height: 0; pointer-events: none; }
.src-chip:hover { border-color: var(--border-strong); color: var(--text); }
.src-chip.on {
  border-color: rgba(124, 140, 255, 0.55);
  background: var(--accent-soft);
  color: var(--text);
  box-shadow: 0 0 0 1px rgba(124, 140, 255, 0.12) inset;
}
.filter-box {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0 0.65rem;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg-input);
  color: var(--text-faint);
  transition: border-color 0.15s var(--ease), box-shadow 0.15s var(--ease);
}
.filter-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 0.18rem var(--accent-soft);
}
.filter-box .filter {
  width: 15rem;
  background: transparent;
  border: none;
  box-shadow: none;
  padding: 0.42rem 0;
  font-size: 0.86rem;
}
.filter-box .filter:focus { border: none; box-shadow: none; background: transparent; }

.local-bar { display: flex; align-items: center; gap: 0.55rem; }
.local-dir {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  min-width: 0;
  max-width: 26rem;
  padding: 0.34rem 0.68rem;
  border-radius: var(--radius);
  background: var(--bg-input);
  border: 1px solid var(--border);
  color: var(--text-dim);
  font-size: 0.86rem;
}
.local-dir svg { color: var(--accent); flex-shrink: 0; }
.local-dir span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.local-count {
  font-size: 0.84rem;
  color: var(--text-dim);
  padding: 0.18rem 0.55rem;
  border-radius: 1rem;
  background: var(--accent-soft);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.local-hint { font-size: 0.8rem; }
.local-filter .filter { width: 18rem; }

.label { color: var(--text-dim); font-size: 0.86rem; white-space: nowrap; }
.chk { display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.88rem; color: var(--text-dim); cursor: pointer; }
.chk:hover { color: var(--text); }
.divider { width: 1px; height: 1.15rem; background: var(--border); margin: 0 0.15rem; }
.dir { flex: 0 1 19rem; min-width: 7rem; color: var(--text-dim); font-size: 0.84rem; padding: 0.4rem 0.6rem; }

.table-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: linear-gradient(180deg, rgba(20, 23, 34, 0.88), rgba(15, 18, 26, 0.88));
  box-shadow: var(--shadow-sm);
}
.results { width: 100%; border-collapse: collapse; table-layout: fixed; font-size: 0.95rem; }
.results thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: rgba(26, 30, 44, 0.94);
  backdrop-filter: blur(0.8rem);
  -webkit-backdrop-filter: blur(0.8rem);
  color: var(--text-faint);
  font-weight: 600;
  text-align: left;
  padding: 0.68rem 0.6rem;
  border-bottom: 1px solid var(--border);
  font-size: 0.82rem;
  letter-spacing: 0.03em;
}
.results tbody td {
  padding: 0.58rem 0.6rem;
  border-bottom: 1px solid rgba(148, 163, 184, 0.07);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.results tbody tr {
  position: relative;
  transition: background 0.12s var(--ease);
}
.results tbody tr:hover { background: rgba(148, 163, 184, 0.055); }
.results tbody tr.row-checked { background: rgba(124, 140, 255, 0.075); }
.results tbody tr.row-playing {
  background: linear-gradient(90deg, rgba(124, 140, 255, 0.2), rgba(154, 108, 255, 0.08) 65%, transparent);
  box-shadow: 0.16rem 0 0 0 var(--accent) inset;
}
.results tbody tr.row-playing .name-text { color: #fff; font-weight: 600; }
.col-chk { width: 2.7rem; text-align: center; }
.col-idx { width: 3rem; text-align: center; color: var(--text-faint); font-variant-numeric: tabular-nums; }
.col-name { width: 26%; }
.name-cell { display: inline-flex; align-items: center; gap: 0.36rem; max-width: 100%; }
.name-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.playing-mark { color: var(--accent); flex-shrink: 0; animation: playingPulse 1.4s ease-in-out infinite; }
.col-artist { width: 15%; }
.col-album { width: 16%; color: var(--text-dim); }
.col-dur { width: 4.4rem; color: var(--text-dim); font-variant-numeric: tabular-nums; }
.col-ext { width: 4.6rem; }
.col-size { width: 6.2rem; color: var(--text-dim); font-variant-numeric: tabular-nums; }
.col-src { width: 5.2rem; color: var(--text-dim); }
.col-act { width: 5.4rem; }
.act-btn { width: 1.75rem; height: 1.75rem; }
.act-btn svg { width: 1rem; height: 1rem; }
.act-label { display: none; }
.more-btn { display: none; }
.act-btn:hover { color: var(--accent); background: var(--accent-soft); }
.local-table .col-name { width: 32%; }
.local-table .col-artist { width: 18%; }
.local-table .col-time { width: 10rem; color: var(--text-dim); font-variant-numeric: tabular-nums; font-size: 0.86rem; }
.local-table .col-lyric { width: 4.5rem; }
.local-table .col-ext { width: 5rem; }
.local-table .col-size { width: 6.5rem; }
.local-table .col-act { width: 5rem; }
.tag {
  display: inline-block;
  min-width: 2.8rem;
  text-align: center;
  padding: 0.1rem 0.45rem;
  border-radius: 0.35rem;
  background: var(--bg-elev-2);
  border: 1px solid var(--border);
  color: var(--text-dim);
  font-size: 0.74rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.03em;
}
.tag.ext-flac { background: rgba(108, 140, 255, 0.16); border-color: rgba(108, 140, 255, 0.35); color: #9db0ff; }
.tag.ext-mp3 { background: rgba(79, 209, 165, 0.14); border-color: rgba(79, 209, 165, 0.32); color: #7ee2c0; }
.tag.ext-m4a, .tag.ext-ogg { background: rgba(154, 108, 255, 0.15); border-color: rgba(154, 108, 255, 0.32); color: #c3a8ff; }
.tag.ext-wav, .tag.ext-ape { background: rgba(255, 180, 84, 0.14); border-color: rgba(255, 180, 84, 0.3); color: #ffc987; }
.tag.tag-lyric { background: var(--ok-soft); border-color: rgba(79, 209, 165, 0.32); color: var(--ok); }
.local-pager {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  padding: 0.15rem 0;
}
.pager-info { font-size: 0.82rem; color: var(--text-dim); font-variant-numeric: tabular-nums; }
.local-pager .btn { height: 1.85rem; padding: 0.2rem 0.65rem; font-size: 0.8rem; }
.empty { text-align: center; color: var(--text-faint); padding: 4rem 1rem !important; white-space: normal !important; }
.empty-inner { display: flex; flex-direction: column; align-items: center; gap: 0.8rem; font-size: 0.94rem; }
.empty-icon { opacity: 0.55; }
.status-bar {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  font-size: 0.84rem;
  padding: 0.1rem 0.3rem 0.05rem;
  min-height: 1.4rem;
}
.status-text { color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.search-live { display: inline-flex; align-items: center; gap: 0.35rem; }
.spin { animation: spin 0.9s linear infinite; }

.ctx-menu {
  position: fixed;
  z-index: 80;
  min-width: 12.5rem;
  padding: 0.35rem;
  background: rgba(24, 28, 42, 0.97);
  backdrop-filter: blur(0.8rem);
  -webkit-backdrop-filter: blur(0.8rem);
  border: 1px solid var(--border-strong);
  border-radius: 0.72rem;
  box-shadow: var(--shadow-md);
  display: flex;
  flex-direction: column;
  gap: 0.08rem;
  animation: panelIn 0.14s var(--ease);
}
.ctx-item {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  text-align: left;
  padding: 0.5rem 0.65rem;
  border-radius: 0.45rem;
  font-size: 0.9rem;
  color: var(--text);
  transition: background 0.12s var(--ease), color 0.12s var(--ease);
}
.ctx-item svg { color: var(--text-faint); flex-shrink: 0; }
.ctx-item:hover { background: var(--accent-soft); color: var(--accent); }
.ctx-item:hover svg { color: var(--accent); }
.ctx-sep { height: 1px; background: var(--border); margin: 0.25rem 0.35rem; }

@keyframes spin { to { transform: rotate(360deg); } }
@keyframes playingPulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.45; }
}

@media (max-width: 768px) {
  .search-page {
    flex: none;
    min-height: 0;
    gap: 0.55rem;
    padding: 0.6rem 0.65rem
      calc(var(--player-bar-h, 10.75rem) + env(safe-area-inset-bottom) + 1.2rem);
  }
  .toolbar-card {
    gap: 0.5rem;
    padding: 0.65rem;
  }

  .search-row {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: stretch;
    gap: 0.5rem;
  }
  .search-box {
    flex: 1 1 0;
    min-width: 0;
    width: auto;
  }
  .search-box .kw {
    min-width: 0;
    padding: 0.68rem 0;
    font-size: 1rem;
  }
  .search-btn {
    flex: 0 0 auto;
    width: auto;
    min-width: 5.2rem;
  }
  .search-row > .btn:not(.search-btn) {
    flex: 1 0 100%;
    width: 100%;
  }

  .source-row {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .source-row > .label { flex-shrink: 0; }
  .src-chips {
    flex: 1 1 0;
    min-width: 0;
    flex-wrap: nowrap;
    overflow-x: auto;
    gap: 0.45rem;
    scrollbar-width: none;
    -webkit-overflow-scrolling: touch;
  }
  .src-chips::-webkit-scrollbar { display: none; }
  .src-chip {
    flex: 0 0 auto;
    min-height: 2.4rem;
    padding: 0.34rem 0.78rem;
    font-size: 0.9rem;
  }
  .source-row > .filter-box { flex: 1 0 100%; }
  .filter-box { width: 100%; }
  .filter-box .filter,
  .local-filter .filter {
    width: 100%;
    min-width: 0;
    font-size: 1rem;
  }
  .spacer { display: none; }
  .label { display: block; }

  .action-row {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: stretch;
    gap: 0.5rem;
  }
  .action-row .btn { width: 100%; }
  .action-row > .btn.primary,
  .action-row > .chk,
  .action-row > .label { grid-column: 1 / -1; }
  .action-row > .dir {
    flex: none;
    width: 100%;
    min-width: 0;
    font-size: 1rem;
    grid-column: auto;
  }
  .action-row > .btn:last-child { grid-column: 1 / -1; }
  .chk {
    min-height: 2.75rem;
    justify-content: flex-start;
    font-size: 0.92rem;
  }
  .divider { display: none; }

  .local-bar {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .local-bar > .btn {
    flex: 1 1 calc(50% - 0.25rem);
    width: auto;
  }
  .local-bar > .local-dir {
    flex: 1 0 100%;
    width: 100%;
    max-width: none;
    min-width: 0;
  }
  .local-bar > .local-count {
    flex: 0 0 auto;
    align-self: auto;
  }
  .local-bar > .btn:last-child {
    flex: 0 0 auto;
    margin-left: auto;
    width: auto;
  }
  .local-hint { white-space: normal; }

  .table-wrap {
    flex: none;
    overflow: visible;
    border: none;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
  }
  .results,
  .results tbody,
  .results tr,
  .results td {
    display: block;
    width: auto;
  }
  .results {
    border-collapse: separate;
    font-size: 0.95rem;
  }
  .results thead { display: none; }
  .results tbody tr {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.16rem 0.4rem;
    margin-bottom: 0.55rem;
    padding: 0.6rem 0.7rem;
    background: linear-gradient(180deg, rgba(24, 28, 42, 0.92), rgba(17, 20, 30, 0.92));
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow-sm);
  }
  .results tbody tr.row-playing {
    box-shadow: 0.16rem 0 0 0 var(--accent) inset;
  }
  .results tbody td {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    min-width: 0;
    padding: 0.12rem 0;
    border: none;
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
    text-align: left;
  }
  .results tbody td::before {
    content: attr(data-label);
    flex-shrink: 0;
    color: var(--text-faint);
    font-size: 0.78rem;
    text-align: left;
  }
  .results tbody td.col-chk::before { content: none; }
  .results tbody td.col-chk {
    position: absolute;
    top: 0.6rem;
    right: 0.6rem;
    padding: 0;
    z-index: 1;
  }
  .results tbody td.col-name {
    display: block;
    flex: 1 0 100%;
    padding: 0 2.2rem 0 0;
    text-align: left;
  }
  .results tbody td.col-name::before { content: none; }
  .results tbody td.col-name .name-cell {
    justify-content: flex-start;
    max-width: 100%;
    min-width: 0;
  }
  .results tbody td.col-name .name-text {
    white-space: normal;
    word-break: break-word;
    font-size: 1rem;
    font-weight: 600;
  }
  .results tbody td.col-artist,
  .results tbody td.col-album {
    display: block;
    flex: 1 0 100%;
    padding: 0;
    text-align: left;
    font-size: 0.85rem;
    line-height: 1.35;
  }
  .results tbody td.col-artist::before,
  .results tbody td.col-album::before { content: none; }
  .results tbody td.col-artist { color: var(--text-dim); }
  .results tbody td.col-album {
    color: var(--text-faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .results tbody td.col-dur,
  .results tbody td.col-ext,
  .results tbody td.col-size,
  .results tbody td.col-src,
  .results tbody td.col-idx,
  .results tbody td.col-lyric,
  .results tbody td.col-time {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.06rem 0.42rem;
    border-radius: 0.35rem;
    background: rgba(148, 163, 184, 0.08);
    font-size: 0.78rem;
    line-height: 1.45;
    text-align: left;
  }
  .results tbody td.col-dur::before,
  .results tbody td.col-ext::before,
  .results tbody td.col-size::before,
  .results tbody td.col-src::before,
  .results tbody td.col-idx::before,
  .results tbody td.col-lyric::before,
  .results tbody td.col-time::before {
    font-size: 0.72rem;
  }
  .results tbody td .tag {
    min-width: 0;
    padding: 0;
    border: none;
    background: transparent;
    font-size: inherit;
  }
  .results .col-chk,
  .results .col-idx,
  .results .col-dur,
  .results .col-ext,
  .results .col-size,
  .results .col-src,
  .results .col-lyric,
  .results .col-time,
  .results .col-act {
    width: auto;
  }
  .results tbody td.col-act {
    display: flex;
    flex: 1 0 100%;
    justify-content: flex-start;
    gap: 0.5rem;
    margin-top: 0.2rem;
    padding-top: 0.45rem;
    border-top: 1px solid rgba(148, 163, 184, 0.08);
  }
  .results tbody td.col-act::before { content: none; }
  .act-btn {
    flex: 1 1 0;
    width: auto;
    height: auto;
    min-width: 44px;
    min-height: 44px;
    gap: 0.3rem;
    padding: 0 0.5rem;
    background: rgba(148, 163, 184, 0.07);
    border: 1px solid var(--border);
  }
  .act-btn svg {
    width: 1.05rem;
    height: 1.05rem;
  }
  .act-label { display: inline; font-size: 0.84rem; }
  .more-btn { display: inline-flex; }

  .local-table tbody td.col-name { order: 1; }
  .local-table tbody td.col-artist { order: 2; }
  .local-table tbody td.col-idx,
  .local-table tbody td.col-ext,
  .local-table tbody td.col-size,
  .local-table tbody td.col-lyric,
  .local-table tbody td.col-time { order: 3; }
  .local-table tbody td.col-act { order: 4; }

  .results tbody tr.empty-row {
    padding: 0;
    background: transparent;
    border: none;
    box-shadow: none;
  }
  .results tbody tr.empty-row td.empty {
    display: block;
    width: 100%;
    padding: 2.5rem 1rem !important;
    text-align: center;
    white-space: normal;
  }
  .local-pager {
    flex-direction: column;
    align-items: stretch;
    gap: 0.45rem;
  }
  .local-pager .btn {
    width: 100%;
    height: auto;
    min-height: 44px;
    font-size: 0.9rem;
  }
  .pager-info { text-align: center; }
  .status-bar {
    flex-direction: column;
    align-items: flex-start;
    gap: 0.25rem;
    padding: 0.15rem 0.15rem 0;
  }
  .status-text {
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
  }
  .search-live { flex-wrap: wrap; }
  .ctx-menu {
    left: 0.65rem !important;
    right: 0.65rem !important;
    top: auto !important;
    bottom: calc(env(safe-area-inset-bottom) + 0.65rem) !important;
    width: auto;
    min-width: 0;
    max-height: 60dvh;
    overflow: auto;
    padding: 0.4rem;
  }
  .ctx-item {
    min-height: 2.75rem;
    padding: 0.65rem 0.75rem;
    font-size: 0.95rem;
  }
}
</style>
