<script setup lang="ts">
import { computed, watch } from 'vue'
import {
  X,
  FolderOpen,
  FolderSearch,
  Copy,
  Trash2,
  RotateCcw,
  Pause,
  Play,
  RefreshCw,
  History,
  HardDriveDownload,
  ListMusic,
  Download,
  FileAudio,
} from 'lucide-vue-next'
import {
  state,
  pauseDownloads,
  resumeDownloads,
  cancelDownloads,
  clearHistory,
  removeHistoryAt,
  reveal,
  openFolder,
  copyText,
  retryFailedDownloads,
  refreshLocalFiles,
  refreshHistory,
  playLocalAt,
  deleteLocalFile,
  migrateLyricsTagged,
  askConfirm,
  outDir,
} from '../state'

const tasks = computed(() => state.downloads)
const history = computed(() => state.history)

function pct(got: number, total: number, status: string): number {
  if (status.startsWith('完成')) return 100
  if (total <= 0) return 0
  return Math.max(0, Math.min(100, Math.round((got / total) * 100)))
}

function taskLabel(job: { name: string; artist: string }) {
  return job.artist ? `${job.name} - ${job.artist}` : job.name
}

function taskFileName(t: { job: { name: string; ext: string }; path: string }) {
  if (t.path) {
    const base = t.path.split(/[\\/]/).pop()
    if (base) return base
  }
  return t.job.name + (t.job.ext ? '.' + t.job.ext : '')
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

async function askClearHistory() {
  askConfirm(`会删掉全部 ${history.value.length} 条记录；已下载的文件不受影响。`, async () => {
    await clearHistory()
  })
}

watch(
  () => state.panelTab,
  (tab) => {
    if (tab === 'files') refreshLocalFiles()
    if (tab === 'history') refreshHistory()
  },
  { immediate: true },
)
</script>

<template>
  <div class="overlay-backdrop" @click.self="state.showDownloads = false">
    <div class="panel dl-panel">
      <div class="panel-head">
        <div class="head-left">
          <span class="head-icon"><Download :size="17" :stroke-width="1.9" /></span>
          <span>下载管理</span>
        </div>
        <div class="tabs">
          <button class="tab" :class="{ active: state.panelTab === 'tasks' }" @click="state.panelTab = 'tasks'">
            <ListMusic :size="15" /> 任务 <span class="count" v-if="tasks.length">{{ tasks.length }}</span>
          </button>
          <button class="tab" :class="{ active: state.panelTab === 'history' }" @click="state.panelTab = 'history'">
            <History :size="15" /> 历史 <span class="count" v-if="history.length">{{ history.length }}</span>
          </button>
          <button class="tab" :class="{ active: state.panelTab === 'files' }" @click="state.panelTab = 'files'">
            <HardDriveDownload :size="15" /> 已下载 <span class="count" v-if="state.localFiles.length">{{ state.localFiles.length }}</span>
          </button>
        </div>
        <button class="icon-btn" @click="state.showDownloads = false"><X :size="17" /></button>
      </div>

      <div class="panel-body">
        <template v-if="state.panelTab === 'tasks'">
          <div v-if="tasks.length === 0" class="empty">
            <span class="empty-icon"><Download :size="30" :stroke-width="1.6" /></span>
            <span>还没有下载任务 —— 在搜索页勾选歌曲后点「下载勾选」或单首的下载按钮</span>
          </div>
          <div v-else class="tasks">
            <div v-for="(t, i) in tasks" :key="i" class="task">
              <div class="task-top">
                <span class="task-idx">{{ i + 1 }}</span>
                <span class="task-name" :title="taskLabel(t.job)">{{ taskLabel(t.job) }}</span>
                <span class="task-status" :class="{ ok: t.status.startsWith('完成'), err: t.status.startsWith('失败') }">
                  {{ t.status }}
                </span>
                <button v-if="t.path" class="btn ghost sm" title="在文件夹中显示" @click="reveal(t.path)">
                  <FolderSearch :size="13" /> 定位
                </button>
                <button
                  class="btn ghost sm"
                  title="复制文件名"
                  @click="copyText(taskFileName(t))"
                >
                  <Copy :size="13" /> 复制名
                </button>
              </div>
              <div class="bar">
                <div class="bar-fill" :style="{ width: pct(t.got, t.total, t.status) + '%' }"></div>
              </div>
            </div>
          </div>
        </template>

        <template v-else-if="state.panelTab === 'history'">
          <div class="hist-actions" v-if="history.length">
            <button class="btn sm" @click="askClearHistory"><Trash2 :size="13" /> 清空历史</button>
          </div>
          <div v-if="history.length === 0" class="empty">
            <span class="empty-icon"><History :size="30" :stroke-width="1.6" /></span>
            <span>暂无下载历史</span>
          </div>
          <table v-else class="data-table">
            <thead>
              <tr>
                <th>歌曲</th>
                <th>格式</th>
                <th>大小</th>
                <th>状态</th>
                <th>时间</th>
                <th class="right-col"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in history" :key="i">
                <td class="cell-strong" data-label="歌曲" :title="r[0]">{{ r[0] }}</td>
                <td data-label="格式"><span class="tag">{{ r[1] || '-' }}</span></td>
                <td class="faint" data-label="大小">{{ r[2] }}</td>
                <td data-label="状态" :class="{ 'ok': r[3] === '完成', 'err': r[3]?.startsWith('失败') }">{{ r[3] }}</td>
                <td class="faint num" data-label="时间">{{ r[5] ? stamp(Number(r[5])) : '' }}</td>
                <td class="row-actions">
                  <button v-if="r[4]" class="icon-btn sm-btn" title="在文件夹中显示" @click="reveal(r[4])">
                    <FolderSearch :size="14" />
                  </button>
                  <button class="icon-btn sm-btn" title="复制歌曲名" @click="copyText(r[0])">
                    <Copy :size="14" />
                  </button>
                  <button class="icon-btn sm-btn danger" title="删除这条历史" @click="removeHistoryAt(i)">
                    <Trash2 :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </template>

        <template v-else>
          <div class="hist-actions" v-if="state.localFiles.length">
            <button class="btn sm" @click="migrateLyricsTagged">整理旧歌词（.lrc / .lrcx）</button>
          </div>
          <div v-if="state.localFiles.length === 0" class="empty">
            <span class="empty-icon"><FileAudio :size="30" :stroke-width="1.6" /></span>
            <span>输出目录里还没有已下载的音频文件</span>
          </div>
          <table v-else class="data-table">
            <thead>
              <tr>
                <th>文件</th>
                <th>大小</th>
                <th>歌词</th>
                <th>修改时间</th>
                <th class="right-col"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(f, i) in state.localFiles" :key="f.path">
                <td class="cell-strong" data-label="文件" :title="f.path">{{ f.name }}</td>
                <td class="faint num" data-label="大小">{{ sizeText(f.size) }}</td>
                <td data-label="歌词">
                  <span class="tag" :class="f.hasLyric ? 'tag-ok' : ''">{{ f.hasLyric ? '有' : '-' }}</span>
                </td>
                <td class="faint num" data-label="修改时间">{{ stamp(f.modTime) }}</td>
                <td class="row-actions">
                  <button
                    v-if="f.playable"
                    class="icon-btn sm-btn"
                    title="播放"
                    @click="playLocalAt(i)"
                  >
                    <Play :size="14" />
                  </button>
                  <button
                    v-else
                    class="icon-btn sm-btn"
                    disabled
                    title="暂不支持播放此格式（支持 mp3 / flac / wav / ogg）"
                  >
                    <Play :size="14" />
                  </button>
                  <button class="icon-btn sm-btn" title="在文件夹中显示" @click="reveal(f.path)">
                    <FolderSearch :size="14" />
                  </button>
                  <button class="icon-btn sm-btn" title="复制文件名" @click="copyText(f.name)">
                    <Copy :size="14" />
                  </button>
                  <button class="icon-btn sm-btn danger" title="删除文件" @click="deleteLocalFile(f.name, f.path)">
                    <Trash2 :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </template>
      </div>

      <div class="panel-foot">
        <button class="btn" @click="openFolder(outDir())"><FolderOpen :size="15" /> 打开目录</button>
        <button
          v-if="!state.downloadRunning && tasks.some((t) => t.status.startsWith('失败') || t.status === '已取消')"
          class="btn"
          @click="retryFailedDownloads"
        >
          <RotateCcw :size="15" /> 重试失败项
        </button>
        <button v-if="state.panelTab === 'files'" class="btn" @click="refreshLocalFiles">
          <RefreshCw :size="15" /> 刷新
        </button>
        <span class="spacer"></span>
        <button v-if="state.downloadRunning && !state.downloadPaused" class="btn" @click="pauseDownloads">
          <Pause :size="15" /> 暂停全部
        </button>
        <button v-if="state.downloadPaused" class="btn primary" @click="resumeDownloads">
          <Play :size="15" /> 继续全部
        </button>
        <button v-if="state.downloadRunning" class="btn danger" @click="cancelDownloads">
          <X :size="15" /> 取消剩余
        </button>
        <button class="btn" @click="state.showDownloads = false">关闭</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dl-panel { width: min(60rem, 90vw); height: min(41rem, 85vh); }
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
.tabs {
  display: flex;
  gap: 0.2rem;
  padding: 0.18rem;
  background: var(--bg-input);
  border: 1px solid var(--border);
  border-radius: 0.6rem;
}
.tab {
  display: inline-flex;
  align-items: center;
  gap: 0.34rem;
  padding: 0.32rem 0.72rem;
  border-radius: 0.45rem;
  color: var(--text-dim);
  font-size: 0.88rem;
  transition: background 0.15s var(--ease), color 0.15s var(--ease);
}
.tab:hover { color: var(--text); }
.tab.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
.count {
  font-size: 0.72rem;
  padding: 0 0.32rem;
  border-radius: 1rem;
  background: rgba(148, 163, 184, 0.16);
  font-variant-numeric: tabular-nums;
}
.tab.active .count { background: rgba(124, 140, 255, 0.25); }
.empty {
  color: var(--text-faint);
  text-align: center;
  padding: 3.5rem 1rem;
  font-size: 0.94rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.7rem;
}
.empty-icon { opacity: 0.5; }
.tasks { display: flex; flex-direction: column; gap: 0.65rem; }
.task {
  background: linear-gradient(180deg, rgba(31, 36, 52, 0.72), rgba(24, 28, 41, 0.72));
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 0.65rem 0.78rem;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  transition: border-color 0.15s var(--ease);
}
.task:hover { border-color: var(--border-strong); }
.task-top { display: flex; align-items: center; gap: 0.55rem; }
.task-idx {
  width: 1.45rem;
  height: 1.45rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 0.4rem;
  background: var(--bg-elev-3);
  color: var(--text-dim);
  font-size: 0.76rem;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}
.task-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.95rem; font-weight: 500; }
.task-status { font-size: 0.82rem; color: var(--text-dim); white-space: nowrap; }
.task-status.ok, .ok { color: var(--ok); }
.task-status.err, .err { color: var(--danger); }
.bar { height: 0.38rem; border-radius: 1rem; background: rgba(148, 163, 184, 0.14); overflow: hidden; }
.bar-fill {
  height: 100%;
  border-radius: 1rem;
  background: var(--grad);
  box-shadow: 0 0 0.6rem rgba(124, 140, 255, 0.45);
  transition: width 0.22s var(--ease);
}
.hist-actions { display: flex; justify-content: flex-end; margin-bottom: 0.6rem; }
.data-table { width: 100%; border-collapse: collapse; font-size: 0.9rem; }
.data-table th {
  text-align: left;
  color: var(--text-faint);
  font-weight: 600;
  font-size: 0.8rem;
  letter-spacing: 0.03em;
  padding: 0.5rem 0.55rem;
  border-bottom: 1px solid var(--border);
}
.data-table td {
  padding: 0.52rem 0.55rem;
  border-bottom: 1px solid rgba(148, 163, 184, 0.07);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 18rem;
}
.data-table tbody tr { transition: background 0.12s var(--ease); }
.data-table tbody tr:hover { background: rgba(148, 163, 184, 0.05); }
.cell-strong { color: var(--text); font-weight: 500; }
.num { font-variant-numeric: tabular-nums; }
.right-col { width: 8.5rem; }
.row-actions { display: flex; align-items: center; gap: 0.1rem; justify-content: flex-end; }
.sm-btn { width: 1.7rem; height: 1.7rem; border-radius: 0.42rem; }
.sm-btn svg { width: 0.92rem; height: 0.92rem; }
.sm-btn:hover { color: var(--accent); background: var(--accent-soft); }
.sm-btn.danger:hover { color: var(--danger); background: var(--danger-soft); }
.tag {
  display: inline-block;
  padding: 0.08rem 0.42rem;
  border-radius: 0.35rem;
  background: var(--bg-elev-2);
  border: 1px solid var(--border);
  color: var(--text-dim);
  font-size: 0.74rem;
  font-weight: 600;
  text-transform: uppercase;
}
.tag.tag-ok { background: var(--ok-soft); border-color: rgba(79, 209, 165, 0.3); color: var(--ok); }

@media (max-width: 768px) {
  .dl-panel {
    width: 100%;
    height: auto;
  }
  .tabs {
    order: 3;
    flex: 1 0 100%;
    display: grid;
    grid-template-columns: repeat(3, 1fr);
  }
  .tab {
    justify-content: center;
    min-height: 2.5rem;
    padding: 0.45rem 0.25rem;
    font-size: 0.84rem;
  }
  .empty { padding: 2.5rem 1rem; }
  .task-top {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 0.45rem 0.5rem;
  }
  .task-idx { grid-column: 1; grid-row: 1; }
  .task-name {
    grid-column: 2;
    grid-row: 1;
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
    word-break: break-word;
  }
  .task-status {
    grid-column: 1 / -1;
    white-space: normal;
  }
  .task-top .btn {
    grid-column: span 1;
    width: 100%;
  }
  .hist-actions { justify-content: stretch; }
  .hist-actions .btn { width: 100%; }

  .data-table,
  .data-table tbody,
  .data-table tr,
  .data-table td {
    display: block;
    width: auto;
  }
  .data-table {
    border-collapse: separate;
    font-size: 0.92rem;
  }
  .data-table thead { display: none; }
  .data-table tbody tr {
    display: flex;
    flex-direction: column;
    gap: 0.22rem;
    margin-bottom: 0.6rem;
    padding: 0.6rem 0.75rem;
    background: linear-gradient(180deg, rgba(24, 28, 42, 0.86), rgba(17, 20, 30, 0.86));
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .data-table td {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    max-width: none;
    padding: 0.14rem 0;
    border: none;
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
    text-align: right;
    word-break: break-word;
  }
  .data-table td::before {
    content: attr(data-label);
    flex-shrink: 0;
    color: var(--text-faint);
    font-size: 0.8rem;
    font-weight: 400;
    text-align: left;
  }
  .data-table td.row-actions {
    justify-content: flex-start;
    gap: 0.55rem;
    margin-top: 0.2rem;
    padding-top: 0.5rem;
    border-top: 1px solid rgba(148, 163, 184, 0.08);
  }
  .data-table td.row-actions::before { content: none; }
  .sm-btn {
    width: 2.75rem;
    height: 2.75rem;
    min-width: 44px;
    min-height: 44px;
    border-radius: var(--radius-sm);
  }
  .sm-btn svg {
    width: 1.15rem;
    height: 1.15rem;
  }
  .right-col { width: auto; }
}
</style>
