<script setup lang="ts">
import { reactive } from 'vue'
import { SlidersHorizontal, X, FolderOpen, RotateCcw, Github } from 'lucide-vue-next'
import { state, pickDir, persistSettings, setStatus, openURL, refreshLocalDir, refreshHistory, refreshLocalFiles } from '../state'
import { Service } from '../../bindings/github.com/lichenxin/lemusic/internal/app'
import type { Settings } from '../../bindings/github.com/lichenxin/lemusic/internal/store'

const form = reactive<Settings>({
  ...(state.settings ?? {
    workers: 4,
    lyric: true,
    limit: 20,
    sources: [],
    sourcesSet: false,
    volume: 80,
    loop: 1,
    outdir: '',
    cachedir: '',
    nameorder: 'name_artist',
    fontscale: 100,
    lyricmode: 'both',
    localdir: '',
    localrecursive: true,
  }),
})

function syncFromState() {
  if (state.settings) Object.assign(form, state.settings)
}

syncFromState()

async function chooseDir(field: 'outdir' | 'cachedir') {
  const dir = await pickDir()
  if (dir) form[field] = dir
}

async function doSave() {
  try {
    if (!state.settings) return
    state.settings = { ...form }
    await persistSettings()
    setStatus('设置已保存')
    state.showSettings = false
    if (state.localDir && state.localLoaded && state.viewMode === 'local') {
      await refreshLocalDir()
    }
  } catch (e) {
    setStatus('保存失败：' + String(e))
  }
}

async function renameNow() {
  const res = await Service.RenameHistoryFiles(form.nameorder)
  const ok = res?.[0] ?? 0
  const skip = res?.[1] ?? 0
  if (ok > 0) {
    await Promise.all([refreshHistory(), refreshLocalFiles()])
  }
  setStatus(`批量改名：成功 ${ok} 首，跳过 ${skip} 首（同名文件已存在 / 文件不在）`)
}
</script>

<template>
  <div class="overlay-backdrop" @click.self="state.showSettings = false">
    <div class="panel settings-panel">
      <div class="panel-head">
        <div class="head-left">
          <span class="head-icon"><SlidersHorizontal :size="17" :stroke-width="1.9" /></span>
          <span>设置</span>
        </div>
        <button class="icon-btn" @click="state.showSettings = false"><X :size="17" /></button>
      </div>
      <div class="panel-body form">
        <div class="section-title">搜索与下载</div>
        <label class="row">
          <span class="row-label">并行下载线程数</span>
          <input class="num-input" type="number" min="1" max="16" v-model.number="form.workers" />
        </label>
        <label class="row">
          <span class="row-label">每页条数（每源，5–50）</span>
          <input class="num-input" type="number" min="5" max="50" v-model.number="form.limit" />
        </label>
        <label class="row">
          <span class="row-label">默认勾选「同时下载歌词」</span>
          <input type="checkbox" v-model="form.lyric" />
        </label>
        <label class="row">
          <span class="row-label">歌词模式（网易云 / 酷我）</span>
          <select v-model="form.lyricmode">
            <option value="both">双语</option>
            <option value="orig">只要原文</option>
            <option value="trans">只要译文</option>
          </select>
        </label>

        <div class="section-title">目录与命名</div>
        <label class="row">
          <span class="row-label">输出目录</span>
          <div class="inline">
            <input :value="form.outdir" readonly placeholder="默认：下载目录/乐音乐" />
            <button class="btn sm" @click="chooseDir('outdir')"><FolderOpen :size="13" /> 选择</button>
            <button class="btn sm" @click="form.outdir = ''">默认</button>
          </div>
        </label>
        <label class="row">
          <span class="row-label">试听缓存目录</span>
          <div class="inline">
            <input :value="form.cachedir" readonly placeholder="默认：输出目录/试听缓存" />
            <button class="btn sm" @click="chooseDir('cachedir')"><FolderOpen :size="13" /> 选择</button>
            <button class="btn sm" @click="form.cachedir = ''">默认</button>
          </div>
        </label>
        <label class="row">
          <span class="row-label">本地目录扫描方式</span>
          <select v-model="form.localrecursive">
            <option :value="true">递归子目录（含所有子目录）</option>
            <option :value="false">仅当前目录</option>
          </select>
        </label>
        <label class="row">
          <span class="row-label">下载文件名顺序</span>
          <select v-model="form.nameorder">
            <option value="name_artist">歌名 - 歌手</option>
            <option value="artist_name">歌手 - 歌名</option>
          </select>
        </label>
        <div class="row">
          <span class="row-label">按文件名顺序批量改名</span>
          <div class="inline">
            <button class="btn sm" @click="renameNow"><RotateCcw :size="13" /> 改名已下载的文件</button>
            <span class="faint hint">同名 .lrc / .lrcx 一起改</span>
          </div>
        </div>

        <div class="section-title">外观</div>
        <label class="row">
          <span class="row-label">界面字号</span>
          <div class="inline">
            <input type="range" min="80" max="120" step="5" v-model.number="form.fontscale" />
            <span class="val">{{ form.fontscale }}%</span>
          </div>
        </label>

        <div class="section-title">播放</div>
        <label class="row">
          <span class="row-label">播放音量</span>
          <div class="inline">
            <input type="range" min="0" max="100" v-model.number="form.volume" />
            <span class="val">{{ form.volume }}</span>
          </div>
        </label>
        <label class="row">
          <span class="row-label">循环模式</span>
          <select v-model.number="form.loop">
            <option :value="0">不循环</option>
            <option :value="1">列表循环</option>
            <option :value="2">单曲循环</option>
          </select>
        </label>
      </div>
      <div class="panel-foot">
        <button class="btn ghost" @click="openURL('https://github.com/lichenxin/lemusic')"><Github :size="14" />GitHub</button>
        <span class="spacer"></span>
        <button class="btn" @click="state.showSettings = false">取消</button>
        <button class="btn primary" @click="doSave">保存设置</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings-panel { width: min(44rem, 88vw); max-height: 88vh; }
.head-left { display: flex; align-items: center; gap: 0.5rem; }
.head-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.9rem;
  height: 1.9rem;
  border-radius: 0.5rem;
  background: var(--accent-soft);
  color: var(--accent);
}
.form { display: flex; flex-direction: column; gap: 0.1rem; }
.section-title {
  font-size: 0.78rem;
  font-weight: 650;
  color: var(--text-faint);
  letter-spacing: 0.06em;
  text-transform: uppercase;
  padding: 0.85rem 0 0.3rem;
}
.section-title:first-child { padding-top: 0; }
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.58rem 0.25rem;
  border-bottom: 1px solid rgba(148, 163, 184, 0.07);
  font-size: 0.93rem;
  min-height: 2.7rem;
}
.row:last-child { border-bottom: none; }
.row-label { color: var(--text-dim); flex-shrink: 0; }
.inline { display: flex; align-items: center; gap: 0.45rem; flex: 1; justify-content: flex-end; }
.inline input:not([type='range']):not([type='checkbox']) { flex: 1; min-width: 8rem; color: var(--text-dim); font-size: 0.86rem; padding: 0.38rem 0.6rem; }
.num-input { width: 5rem; text-align: center; font-variant-numeric: tabular-nums; }
.inline input[type='range'] {
  flex: 1;
  padding: 0;
  border: none;
  background: transparent;
  box-shadow: none;
  accent-color: var(--accent);
}
.val {
  width: 3.2rem;
  text-align: center;
  color: var(--accent);
  font-size: 0.84rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  padding: 0.18rem 0.3rem;
  border-radius: 0.4rem;
  background: var(--accent-soft);
}
.hint { font-size: 0.78rem; white-space: nowrap; }
select { min-width: 9rem; padding: 0.4rem 0.62rem; font-size: 0.88rem; }

@media (max-width: 768px) {
  .settings-panel {
    width: 100%;
    max-height: calc(100dvh - env(safe-area-inset-top) - env(safe-area-inset-bottom) - 1rem);
  }
  .form { gap: 0.15rem; }
  .section-title { padding: 0.75rem 0 0.25rem; }
  .row {
    flex-direction: column;
    align-items: stretch;
    gap: 0.45rem;
    min-height: 0;
    padding: 0.6rem 0.1rem;
  }
  .row-label { flex-shrink: 1; }
  .inline {
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    width: 100%;
    gap: 0.45rem;
  }
  .inline input:not([type='range']):not([type='checkbox']) {
    flex: none;
    width: 100%;
    min-width: 0;
    padding: 0.55rem 0.65rem;
    font-size: 1rem;
  }
  .num-input { width: 100%; }
  .inline input[type='range'] {
    flex: none;
    width: 100%;
    height: 2.2rem;
  }
  .val {
    align-self: flex-end;
    width: 3.6rem;
  }
  .inline .btn { width: 100%; }
  .hint { white-space: normal; }
  select {
    width: 100%;
    min-width: 0;
    min-height: 44px;
    padding: 0.55rem 0.65rem;
    font-size: 1rem;
  }
  .row > input[type='checkbox'] { align-self: flex-start; }
}
</style>
