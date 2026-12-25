<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { Download, Info, Settings, Music2, TriangleAlert } from 'lucide-vue-next'
import { state, initState, resolveConfirm, playerToggle, playerNext, playerPrev } from './state'
import SearchPage from './components/SearchPage.vue'
import PlayerBar from './components/PlayerBar.vue'
import LyricOverlay from './components/LyricOverlay.vue'
import DownloadPanel from './components/DownloadPanel.vue'
import SettingsOverlay from './components/SettingsOverlay.vue'
import AboutOverlay from './components/AboutOverlay.vue'

function onKeydown(e: KeyboardEvent) {
  const target = e.target
  if (target instanceof HTMLElement) {
    const tag = target.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || tag === 'BUTTON' || target.isContentEditable) {
      if (e.key !== 'Escape') return
    }
  }
  if (e.key === 'Escape') {
    if (state.confirm) {
      resolveConfirm(false)
      e.preventDefault()
      return
    }
    if (state.showSettings) state.showSettings = false
    else if (state.showAbout) state.showAbout = false
    else if (state.showDownloads) state.showDownloads = false
    else if (state.showLyrics) state.showLyrics = false
    else return
    e.preventDefault()
    return
  }
  if (e.metaKey || e.ctrlKey || e.altKey) return
  if (e.code === 'Space') {
    if (state.player.playing || state.player.queue?.length) {
      e.preventDefault()
      playerToggle()
    }
    return
  }
  if (!state.player.queue?.length) return
  if (e.key === 'ArrowRight') {
    e.preventDefault()
    playerNext()
  } else if (e.key === 'ArrowLeft') {
    e.preventDefault()
    playerPrev()
  }
}

onMounted(() => {
  initState().catch((e) => console.error('init failed', e))
  window.addEventListener('keydown', onKeydown)
})
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div class="app-shell">
    <header class="titlebar">
      <div class="brand">
        <span class="brand-tile"><Music2 :size="15" :stroke-width="2.1" /></span>
        <span class="brand-name">乐音乐</span>
        <span class="brand-ver" v-if="state.info.version">v{{ state.info.version }}</span>
      </div>
      <div class="actions">
        <button
          class="icon-btn"
          :class="{ active: state.showDownloads }"
          title="下载管理"
          @click="state.showDownloads = !state.showDownloads; state.panelTab = 'tasks'"
        >
          <Download :size="18" :stroke-width="1.9" />
          <span v-if="state.downloadRunning" class="dot"></span>
        </button>
        <button
          class="icon-btn"
          :class="{ active: state.showSettings }"
          title="设置"
          @click="state.showSettings = !state.showSettings"
        >
          <Settings :size="18" :stroke-width="1.9" />
        </button>
        <button
          class="icon-btn"
          :class="{ active: state.showAbout }"
          title="关于"
          @click="state.showAbout = !state.showAbout"
        >
          <Info :size="18" :stroke-width="1.9" />
        </button>
      </div>
    </header>

    <main class="main">
      <SearchPage />
    </main>

    <PlayerBar />
    <LyricOverlay />

    <DownloadPanel v-if="state.showDownloads" />
    <SettingsOverlay v-if="state.showSettings" />
    <AboutOverlay v-if="state.showAbout" />

    <div v-if="state.confirm" class="overlay-backdrop confirm-backdrop" @click.self="resolveConfirm(false)">
      <div class="panel confirm-panel">
        <div class="confirm-body">
          <span class="confirm-icon"><TriangleAlert :size="20" :stroke-width="1.9" /></span>
          <div class="confirm-text">{{ state.confirm.text }}</div>
        </div>
        <div class="panel-foot">
          <button class="btn" @click="resolveConfirm(false)">取消</button>
          <button class="btn primary" @click="resolveConfirm(true)">确定</button>
        </div>
      </div>
    </div>

    <div v-if="state.toast" class="toast">{{ state.toast }}</div>
  </div>
</template>

<style scoped>
.app-shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background:
    radial-gradient(60rem 24rem at 12% -10%, rgba(108, 140, 255, 0.12), transparent 60%),
    radial-gradient(46rem 22rem at 96% -12%, rgba(154, 108, 255, 0.1), transparent 62%),
    var(--bg);
}
.titlebar {
  height: 2.9rem;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 0.72rem 0 5.6rem;
  background: linear-gradient(180deg, rgba(22, 26, 38, 0.94), rgba(16, 19, 28, 0.82));
  backdrop-filter: blur(1rem);
  -webkit-backdrop-filter: blur(1rem);
  border-bottom: 1px solid var(--border);
  --wails-draggable: drag;
}
.brand { display: flex; align-items: center; gap: 0.52rem; pointer-events: none; }
.brand-tile {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.65rem;
  height: 1.65rem;
  border-radius: 0.5rem;
  background: var(--grad);
  color: #fff;
  box-shadow: 0 0.2rem 0.7rem var(--accent-glow);
}
.brand-name { font-size: 1rem; font-weight: 650; letter-spacing: 0.02em; }
.brand-ver {
  font-size: 0.74rem;
  color: var(--text-faint);
  padding: 0.08rem 0.42rem;
  border-radius: 1rem;
  background: rgba(148, 163, 184, 0.1);
  border: 1px solid var(--border);
  font-variant-numeric: tabular-nums;
}
.actions { display: flex; align-items: center; gap: 0.25rem; }
.dot {
  position: absolute;
  top: 0.34rem;
  right: 0.34rem;
  width: 0.42rem;
  height: 0.42rem;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0.5rem var(--accent);
  animation: pulse 1.6s ease-in-out infinite;
}
.main { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.confirm-backdrop { z-index: 70; }
.confirm-panel { width: min(26rem, 82vw); }
.confirm-body {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
  padding: 1.25rem 1.25rem 0.95rem;
}
.confirm-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  border-radius: 0.6rem;
  background: var(--warn-soft);
  color: var(--warn);
}
.confirm-text { font-size: 0.94rem; line-height: 1.6; color: var(--text-dim); padding-top: 0.2rem; }
.toast {
  position: fixed;
  left: 50%;
  bottom: 6rem;
  transform: translateX(-50%);
  background: rgba(22, 26, 38, 0.94);
  backdrop-filter: blur(0.8rem);
  -webkit-backdrop-filter: blur(0.8rem);
  border: 1px solid var(--border-strong);
  border-radius: 0.72rem;
  padding: 0.62rem 1.1rem;
  font-size: 0.9rem;
  color: var(--text);
  box-shadow: var(--shadow-md), 0 0 0 1px var(--accent-softer) inset;
  z-index: 60;
  max-width: 72vw;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  animation: toastIn 0.2s var(--ease);
}
@keyframes pulse {
  0%, 100% { opacity: 1; transform: scale(1); }
  50% { opacity: 0.55; transform: scale(0.82); }
}
@keyframes toastIn {
  from { opacity: 0; transform: translate(-50%, 0.5rem); }
  to { opacity: 1; transform: translate(-50%, 0); }
}

@media (max-width: 768px) {
  .app-shell {
    height: auto;
    min-height: 100dvh;
  }
  .titlebar {
    height: auto;
    min-height: calc(2.9rem + env(safe-area-inset-top));
    padding: calc(env(safe-area-inset-top) + 0.25rem) calc(env(safe-area-inset-right) + 0.6rem)
      0.25rem calc(env(safe-area-inset-left) + 0.6rem);
    --wails-draggable: no-drag;
  }
  .brand-ver { display: none; }
  .main { flex: none; }
  .confirm-panel { width: 100%; }
  .confirm-body {
    flex-direction: column;
    align-items: stretch;
    padding: 1rem 1rem 0.75rem;
    gap: 0.65rem;
  }
  .confirm-text { padding-top: 0; font-size: 0.98rem; }
  .toast {
    left: 0.75rem;
    right: 0.75rem;
    top: calc(env(safe-area-inset-top) + 3.6rem);
    bottom: auto;
    transform: none;
    max-width: none;
    white-space: normal;
    text-align: center;
    animation: fadeIn 0.2s var(--ease);
  }
}
</style>
