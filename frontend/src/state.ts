import { reactive } from 'vue'
import { Events } from '@wailsio/runtime'
import { Service } from '../bindings/github.com/lichenxin/lemusic/internal/app'
import type {
  SearchProgress,
  SearchSourceResult,
  SearchDone,
  DownloadEvent,
  DownloadDone,
  PlayerState,
  PlayerProgress,
  PlayerLyrics,
  DownloadTask,
  Info,
  LocalFile,
} from '../bindings/github.com/lichenxin/lemusic/internal/app'
import type { SongRow } from '../bindings/github.com/lichenxin/lemusic/internal/model'
import type { Settings } from '../bindings/github.com/lichenxin/lemusic/internal/store'
import type { SourceInfo } from '../bindings/github.com/lichenxin/lemusic/internal/download'

export const emptyPlayer: PlayerState = {
  index: -1,
  playing: false,
  streaming: false,
  streamOpened: false,
  waiting: false,
  position: 0,
  duration: 0,
  ratio: 0,
  volume: 80,
  muted: false,
  loopMode: 1,
  bufRatio: 1,
  name: '',
  err: '',
  lyricIndex: -1,
  lyricSung: 0,
  queue: [],
  locals: [],
  queueLocalOnly: false,
}

export const emptyLyrics: PlayerLyrics = {
  index: -1,
  title: '',
  lines: [],
  secs: [],
  wtLine: [],
  wtSec: [],
  wtEnd: [],
  untimed: false,
  shift: 0,
  mode: 'both',
  lrcPath: '',
}

export const state = reactive({
  info: { name: '乐音乐', version: '', outDir: '' } as Info,
  settings: null as Settings | null,
  sources: [] as SourceInfo[],
  keyword: '',
  rows: [] as SongRow[],
  rowKeys: [] as string[],
  selected: [] as number[],
  filter: '',
  searching: false,
  searchMsgs: [] as string[],
  hits: 0,
  durationMs: 0,
  status: '',
  downloads: [] as DownloadTask[],
  downloadRunning: false,
  downloadPaused: false,
  history: [] as string[][],
  player: { ...emptyPlayer } as PlayerState,
  lyrics: { ...emptyLyrics } as PlayerLyrics,
  showLyrics: false,
  showDownloads: false,
  showSettings: false,
  showAbout: false,
  panelTab: 'tasks' as 'tasks' | 'history' | 'files',
  localFiles: [] as LocalFile[],
  viewMode: 'search' as 'search' | 'local',
  localDir: '',
  localTracks: [] as LocalFile[],
  localLoaded: false,
  localLoading: false,
  localFilter: '',
  toast: '',
  confirm: null as { text: string; onOk: () => void } | null,
})

type SearchPart = { index: number; source: string; rows: SongRow[] }

let searchParts: SearchPart[] = []
let autoSelectAll = true

function rebuildSearchRows() {
  const prevSelectedKeys = new Set<string>()
  for (const idx of state.selected) {
    const key = state.rowKeys[idx]
    if (key != null) prevSelectedKeys.add(key)
  }
  const rows: SongRow[] = []
  const keys: string[] = []
  for (const part of searchParts) {
    part.rows.forEach((row, j) => {
      rows.push(row)
      keys.push(`${part.index}:${j}`)
    })
  }
  const selected: number[] = []
  for (let i = 0; i < keys.length; i++) {
    if (autoSelectAll || prevSelectedKeys.has(keys[i])) selected.push(i)
  }
  state.rows = rows
  state.rowKeys = keys
  state.selected = selected
  state.hits = rows.length
}

export function askConfirm(text: string, onOk: () => void) {
  state.confirm = { text, onOk }
}

export function resolveConfirm(ok: boolean) {
  const c = state.confirm
  state.confirm = null
  if (ok && c) c.onOk()
}

let toastTimer: ReturnType<typeof setTimeout> | undefined

export function setStatus(text: string) {
  state.status = text
  state.toast = text
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (state.toast = ''), 3500)
}

export function applyFontScale() {
  const scale = state.settings?.fontscale ?? 100
  document.documentElement.style.fontSize = `${(16 * scale) / 100}px`
}

export function outDir(): string {
  return state.settings?.outdir?.trim() || state.info.outDir || ''
}

export function activeSourceIds(): string[] {
  const enabled = state.sources.filter((s) => s.enabled)
  const enabledSet = new Set(enabled.map((s) => s.id))
  if (state.settings?.sourcesSet) {
    const saved = (state.settings.sources ?? []).filter((id) => enabledSet.has(id))
    if (saved.length > 0) return saved
  }
  return enabled.map((s) => s.id)
}

export async function initState() {
  Events.On('search:progress', (ev: { data: SearchProgress }) => {
    const d = ev.data
    if (d.kind === 'search') {
      state.searchMsgs.push(`${d.source} 命中 ${d.count} 首`)
    } else if (d.kind === 'serror') {
      state.searchMsgs.push(`${d.source} 失败：${d.message ?? ''}`)
    }
  })
  Events.On('search:source', (ev: { data: SearchSourceResult }) => {
    const d = ev.data
    if (d.index == null || d.index < 0) return
    const existing = searchParts.find((p) => p.index === d.index)
    if (existing) {
      existing.source = d.source
      existing.rows = d.rows ?? []
    } else {
      searchParts.push({ index: d.index, source: d.source, rows: d.rows ?? [] })
    }
    rebuildSearchRows()
  })
  Events.On('search:done', (ev: { data: SearchDone }) => {
    state.searching = false
    if (ev.data.cancelled) {
      setStatus('搜索已取消')
      return
    }
    const rows = ev.data.rows ?? []
    if (rows.length !== state.rows.length) {
      state.rows = rows
      state.rowKeys = rows.map((_, i) => `final:${i}`)
      state.selected = autoSelectAll ? rows.map((_, i) => i) : []
    }
    state.hits = ev.data.hits ?? state.rows.length
    state.durationMs = ev.data.durationMs ?? 0
    setStatus(`搜索完成：命中 ${state.hits} 首（${state.durationMs} ms）`)
  })
  Events.On('download:event', (ev: { data: DownloadEvent }) => {
    const d = ev.data
    if (d.task && d.job >= 0 && d.job < state.downloads.length) {
      state.downloads[d.job] = d.task
    }
    if (d.kind === 'fatal') {
      setStatus('下载器出错：' + (d.err ?? ''))
    }
  })
  Events.On('download:done', (ev: { data: DownloadDone }) => {
    const d = ev.data
    state.downloadRunning = false
    state.downloadPaused = false
    refreshHistory()
    if (d.cancelled) {
      setStatus('已取消剩余任务（已下完的文件保留）')
    } else {
      setStatus(`下载结束：成功 ${d.done} / 失败 ${d.fail} / 歌词 ${d.lyricCount}`)
    }
  })
  Events.On('player:state', (ev: { data: PlayerState }) => {
    state.player = ev.data
  })
  Events.On('player:progress', (ev: { data: PlayerProgress }) => {
    const d = ev.data
    const p = state.player
    p.index = d.index
    p.playing = d.playing
    p.streaming = d.streaming
    p.streamOpened = d.streamOpened
    p.waiting = d.waiting
    p.position = d.position
    p.duration = d.duration
    p.ratio = d.ratio
    p.bufRatio = d.bufRatio
    p.lyricIndex = d.lyricIndex
    p.lyricSung = d.lyricSung
    p.err = d.err ?? ''
  })
  Events.On('player:lyrics', (ev: { data: PlayerLyrics }) => {
    state.lyrics = ev.data
  })
  Events.On('app:status', (ev: { data: { text: string } }) => {
    setStatus(ev.data.text)
  })
  Events.On('settings:changed', (ev: { data: Settings }) => {
    state.settings = ev.data
    applyFontScale()
  })

  const [info, settings, sources, history, tasks, player] = await Promise.all([
    Service.Info(),
    Service.GetSettings(),
    Service.GetSources(),
    Service.GetHistory(),
    Service.GetDownloadTasks(),
    Service.GetPlayerState(),
  ])
  state.info = info
  state.settings = settings
  state.localDir = settings?.localdir?.trim() ?? ''
  state.sources = (sources ?? []).filter((s) => s.id)
  state.history = (history ?? []).filter((r): r is string[] => Array.isArray(r))
  state.downloads = tasks ?? []
  state.player = player
  state.downloadRunning = await Service.IsDownloading()
  applyFontScale()
}

export async function refreshHistory() {
  const history = await Service.GetHistory()
  state.history = (history ?? []).filter((r): r is string[] => Array.isArray(r))
}

export async function doSearch() {
  const q = state.keyword.trim()
  if (!q || state.searching) return
  state.viewMode = 'search'
  state.searching = true
  searchParts = []
  autoSelectAll = true
  state.rows = []
  state.rowKeys = []
  state.selected = []
  state.searchMsgs = []
  state.hits = 0
  state.durationMs = 0
  try {
    await Service.StartSearch(q, activeSourceIds(), state.settings?.limit ?? 20)
    setStatus('搜索中…')
  } catch (e) {
    state.searching = false
    setStatus('搜索启动失败：' + String(e))
  }
}

export async function cancelSearch() {
  await Service.CancelSearch()
}

export function toggleSource(id: string) {
  if (!state.settings) return
  const cur = new Set(activeSourceIds())
  if (cur.has(id)) cur.delete(id)
  else cur.add(id)
  state.settings.sources = [...cur]
  state.settings.sourcesSet = true
  persistSettings()
}

export async function persistSettings() {
  if (!state.settings) return
  state.settings = await Service.SaveSettings(state.settings)
  applyFontScale()
}

export function toggleSelect(idx: number) {
  const pos = state.selected.indexOf(idx)
  if (pos >= 0) state.selected.splice(pos, 1)
  else state.selected.push(idx)
  autoSelectAll = state.rows.length > 0 && state.selected.length === state.rows.length
}

export function selectAll() {
  state.selected = state.rows.map((_, i) => i)
  autoSelectAll = true
}

export function selectNone() {
  state.selected = []
  autoSelectAll = false
}

export function selectedRows(): SongRow[] {
  const set = new Set(state.selected)
  return state.rows.filter((_, i) => set.has(i))
}

export async function downloadRows(rows: SongRow[]) {
  if (rows.length === 0) {
    setStatus('还没有勾选要下载的歌')
    return
  }
  try {
    const tasks = await Service.StartDownload(rows, outDir(), state.settings?.lyric ?? true)
    state.downloads = tasks ?? []
    state.downloadRunning = true
    state.downloadPaused = false
    state.showDownloads = true
    state.panelTab = 'tasks'
    setStatus(`开始下载 ${rows.length} 首…`)
  } catch (e) {
    setStatus('无法开始下载：' + String(e))
  }
}

export function downloadChecked() {
  return downloadRows(selectedRows())
}

export function downloadOne(row: SongRow) {
  return downloadRows([row])
}

export async function downloadLyricOnly(rows: SongRow[]) {
  if (rows.length === 0) {
    setStatus('没有可下载歌词的歌')
    return
  }
  try {
    const tasks = await Service.StartDownloadLyricOnly(rows, outDir())
    state.downloads = tasks ?? []
    state.downloadRunning = true
    state.downloadPaused = false
    state.showDownloads = true
    state.panelTab = 'tasks'
    setStatus(`开始下载歌词 ${rows.length} 首…`)
  } catch (e) {
    setStatus('无法下载歌词：' + String(e))
  }
}

export async function downloadCurrentLyric() {
  const ok = await Service.DownloadCurrentLyric()
  if (ok) {
    const tasks = await Service.GetDownloadTasks()
    state.downloads = tasks ?? []
    state.downloadRunning = true
    state.downloadPaused = false
    state.showDownloads = true
    state.panelTab = 'tasks'
  }
}

export async function retryFailedDownloads() {
  const jobs = state.downloads
    .filter((t) => t.status.startsWith('失败') || t.status === '已取消')
    .map((t) => t.job)
  if (jobs.length === 0) {
    setStatus('没有失败/取消的可以重试')
    return
  }
  await downloadRows(jobs)
}

export async function refreshLocalFiles() {
  try {
    const files = await Service.ListLocalFiles(outDir())
    state.localFiles = files ?? []
  } catch {
    state.localFiles = []
  }
}

export async function playLocalAt(idx: number) {
  if (idx < 0 || idx >= state.localFiles.length) return
  const paths = state.localFiles.map((f) => f.path)
  const ok = await Service.PlayLocalFiles(paths, idx)
  if (ok) setStatus('播放：' + state.localFiles[idx].name)
}

export async function deleteLocalFile(name: string, path: string) {
  askConfirm(`删除「${name}」及其同名歌词？此操作不可撤销。`, async () => {
    if (await Service.DeleteLocalFile(path)) {
      setStatus('已删除：' + name)
      await refreshLocalFiles()
      await refreshHistory()
    } else {
      setStatus('删除失败（文件被占用？）')
    }
  })
}

export async function migrateLyricsTagged() {
  const n = await Service.MigrateTaggedLRC(outDir())
  if (n > 0) {
    setStatus(`已整理 ${n} 个歌词（.lrc 去标签，逐字数据移到 .lrcx）`)
    await refreshLocalFiles()
  } else {
    setStatus('没有需要整理的旧歌词')
  }
}

export async function findLocalFor(row: SongRow) {
  return await Service.FindLocalPath(row, outDir())
}

export function playFromRow(idx: number) {
  if (idx < 0 || idx >= state.rows.length) return
  return playRows(state.rows, idx)
}

export async function playRows(rows: SongRow[], start: number) {
  try {
    const ok = await Service.PlayTable(rows, start, outDir())
    if (ok) setStatus(`播放：${rows[start].name} - ${rows[start].artist}`)
  } catch (e) {
    setStatus('播放失败：' + String(e))
  }
}

export async function playerToggle() {
  await Service.PlayerToggle()
}
export async function playerNext() {
  await Service.PlayerNext()
}
export async function playerPrev() {
  await Service.PlayerPrev()
}
export async function playerSeek(sec: number) {
  await Service.PlayerSeek(sec)
}
export async function playerSeekRatio(r: number) {
  const d = state.player.duration
  if (d > 0) await Service.PlayerSeek(d * Math.max(0, Math.min(1, r)))
}
export async function playerSetVolume(v: number) {
  await Service.PlayerSetVolume(v)
}
export async function playerToggleLoop() {
  const next = ((state.player.loopMode ?? 1) + 1) % 3
  await Service.PlayerSetLoop(next)
}
export async function playerSetMuted(m: boolean) {
  await Service.PlayerSetMuted(m)
}

export async function pauseDownloads() {
  const ok = await Service.PauseDownloads()
  if (ok) {
    state.downloadPaused = true
    setStatus('已暂停下载')
  }
}
export async function resumeDownloads() {
  const ok = await Service.ResumeDownloads()
  if (ok) {
    state.downloadPaused = false
    setStatus('继续下载')
  }
}
export async function cancelDownloads() {
  const ok = await Service.CancelDownloads()
  if (ok) setStatus('正在取消剩余任务…')
}

export async function clearHistory() {
  if (await Service.ClearHistory()) {
    await refreshHistory()
    setStatus('历史已清空（文件没动）')
  }
}

export async function removeHistoryAt(idx: number) {
  if (await Service.RemoveHistory(idx)) {
    await refreshHistory()
    setStatus('已删除 1 条历史记录')
  }
}

export async function reveal(path: string) {
  if (!path) return
  const ok = await Service.Reveal(path)
  if (!ok) setStatus('找不到这个文件：' + path)
}

export async function openFolder(path: string) {
  if (!path) return
  await Service.OpenFolder(path)
}

export async function openURL(url: string) {
  await Service.OpenURL(url)
}

export async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    setStatus('已复制：' + text)
  } catch {
    setStatus('复制失败')
  }
}

export async function pickDir(): Promise<string> {
  try {
    return await Service.PickDirectory()
  } catch {
    return ''
  }
}

export function fmtTime(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return '0:00'
  const s = Math.floor(sec)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

export function rowMatchesFilter(r: SongRow, q: string): boolean {
  const query = q.trim()
  if (!query) return true
  const words = query.replace(/　/g, ' ').split(/\s+/).map((w) => w.trim()).filter(Boolean)
  if (words.length === 0) return true
  for (const w of words) {
    let field = ''
    let val = w
    const ci = w.indexOf(':')
    const fi = w.indexOf('：')
    const k = ci > 0 ? ci : fi > 0 ? fi : -1
    if (k > 0) {
      field = w.slice(0, k).toLowerCase()
      val = w.slice(k + 1)
    }
    let hay = ''
    if (field === '歌手' || field === 'artist') hay = r.artist
    else if (field === '专辑' || field === 'album') hay = r.album
    else if (field === '歌名' || field === 'name' || field === 'title') hay = r.name
    else hay = `${r.name} ${r.artist} ${r.album}`
    if (!hay.toLowerCase().includes(val.toLowerCase())) return false
  }
  return true
}


function localRecursive(): boolean {
  return state.settings?.localrecursive ?? true
}

function saveLocalDirSetting(dir: string) {
  if (!state.settings) return
  state.settings.localdir = dir
  persistSettings().catch((e) => console.error('save localdir failed', e))
}

async function pickLocalDirAndLoad(): Promise<boolean> {
  try {
    const dir = await Service.PickMusicDirectory()
    if (!dir) return false
    state.localDir = dir
    saveLocalDirSetting(dir)
    await loadLocalDir(dir, true)
    return true
  } catch (e) {
    setStatus('选择目录失败：' + String(e))
    return false
  }
}

async function resetLocalDirAndPick() {
  state.localDir = ''
  state.localLoaded = false
  state.localTracks = []
  saveLocalDirSetting('')
  if (state.viewMode === 'local') state.viewMode = 'search'
  await pickLocalDirAndLoad()
}

// openLocalDir always opens the directory picker (used by "更换目录").
export async function openLocalDir() {
  await pickLocalDirAndLoad()
}

// enterLocalPlay is the main "本地播放" entry: picks a directory on first use,
// otherwise jumps straight into the local list and refreshes in the background.
export async function enterLocalPlay() {
  if (!state.localDir) {
    await pickLocalDirAndLoad()
    return
  }
  if (!state.localLoaded) {
    const ok = await loadLocalDir(state.localDir, true)
    if (!ok) {
      setStatus('本地播放目录不可用，请重新选择目录')
      await resetLocalDirAndPick()
    }
    return
  }
  state.viewMode = 'local'
  setStatus(`本地播放：${state.localDir}`)
  void refreshLocalDirBackground()
}

async function refreshLocalDirBackground() {
  const dir = state.localDir
  if (!dir) return
  try {
    const files = await Service.ScanLocalDir(dir, localRecursive())
    if (state.localDir !== dir) return
    state.localTracks = files ?? []
    state.localLoaded = true
    setStatus(`已刷新本地音乐 ${state.localTracks.length} 首（${dir}）`)
  } catch (e) {
    if (state.localDir !== dir) return
    setStatus('本地播放目录不可用：' + String(e))
    await resetLocalDirAndPick()
  }
}

export async function loadLocalDir(dir: string, resetFilter = true): Promise<boolean> {
  state.viewMode = 'local'
  state.localDir = dir
  state.localLoading = true
  if (resetFilter) state.localFilter = ''
  try {
    const files = await Service.ScanLocalDir(dir, localRecursive())
    state.localTracks = files ?? []
    state.localLoaded = true
    setStatus(`已加载本地音乐 ${state.localTracks.length} 首（${dir}）`)
    return true
  } catch (e) {
    state.localTracks = []
    state.localLoaded = false
    setStatus('扫描目录失败：' + String(e))
    return false
  } finally {
    state.localLoading = false
  }
}

export async function refreshLocalDir() {
  if (!state.localDir) {
    await pickLocalDirAndLoad()
    return
  }
  const ok = await loadLocalDir(state.localDir, false)
  if (!ok) {
    setStatus('本地播放目录不可用，请重新选择目录')
    await resetLocalDirAndPick()
  }
}

export function backToSearchView() {
  state.viewMode = 'search'
}

export async function playLocalTrack(originalIndex: number) {
  if (originalIndex < 0 || originalIndex >= state.localTracks.length) return
  const paths = state.localTracks.map((f) => f.path)
  const track = state.localTracks[originalIndex]
  const ok = await Service.PlayLocalFiles(paths, originalIndex)
  if (ok) {
    const label = track.artist ? `${track.title} - ${track.artist}` : track.title || track.name
    setStatus(`播放：${label}（本地共 ${paths.length} 首）`)
  } else {
    setStatus('打不开这首音频（文件坏了？或本机没有可用的音频设备）')
  }
}

export function localRowMatches(f: LocalFile, q: string): boolean {
  const query = q.trim()
  if (!query) return true
  const words = query
    .replace(/　/g, ' ')
    .split(/\s+/)
    .map((w) => w.trim())
    .filter(Boolean)
  if (words.length === 0) return true
  for (const w of words) {
    let field = ''
    let val = w
    const ci = w.indexOf(':')
    const fi = w.indexOf('：')
    const k = ci > 0 ? ci : fi > 0 ? fi : -1
    if (k > 0) {
      field = w.slice(0, k).toLowerCase()
      val = w.slice(k + 1)
    }
    let hay = ''
    if (field === '歌手' || field === 'artist') hay = f.artist
    else if (field === '歌名' || field === 'name' || field === 'title') hay = f.title || f.name
    else hay = `${f.title || ''} ${f.artist || ''} ${f.name}`
    if (!hay.toLowerCase().includes(val.toLowerCase())) return false
  }
  return true
}
