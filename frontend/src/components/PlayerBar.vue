<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  SkipBack,
  SkipForward,
  Play,
  Pause,
  Repeat,
  Repeat1,
  MicVocal,
  Volume2,
  VolumeX,
  Music2,
  LoaderCircle,
} from 'lucide-vue-next'
import {
  state,
  playerToggle,
  playerNext,
  playerPrev,
  playerSeekRatio,
  playerSetVolume,
  playerToggleLoop,
  playerSetMuted,
  fmtTime,
} from '../state'

const barRef = ref<HTMLElement | null>(null)
let resizeObserver: ResizeObserver | undefined

onMounted(() => {
  if (!barRef.value) return
  const updateHeight = () => {
    const h = barRef.value?.getBoundingClientRect().height ?? 0
    if (h > 0) document.documentElement.style.setProperty('--player-bar-h', `${Math.round(h)}px`)
  }
  updateHeight()
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(updateHeight)
    resizeObserver.observe(barRef.value)
  }
})

onUnmounted(() => {
  resizeObserver?.disconnect()
  resizeObserver = undefined
})

const dragging = ref(false)
const dragVal = ref(0)

const progVal = computed(() => {
  if (dragging.value) return dragVal.value
  return Math.round((state.player.ratio || 0) * 1000)
})
const progFill = computed(() => `${Math.max(0, Math.min(100, progVal.value / 10))}%`)

function onProgInput(e: Event) {
  dragging.value = true
  dragVal.value = Number((e.target as HTMLInputElement).value)
}
function onProgChange(e: Event) {
  dragVal.value = Number((e.target as HTMLInputElement).value)
  dragging.value = false
  playerSeekRatio(dragVal.value / 1000)
}

const localVol = ref(state.player.volume ?? 80)
const volDragging = ref(false)
watch(
  () => state.player.volume,
  (v) => {
    if (!volDragging.value) localVol.value = v
  },
)
function onVolInput(e: Event) {
  volDragging.value = true
  localVol.value = Number((e.target as HTMLInputElement).value)
}
function onVolChange(e: Event) {
  volDragging.value = false
  playerSetVolume(Number((e.target as HTMLInputElement).value))
}

const loopTitle = computed(() => {
  const m = state.player.loopMode
  if (m === 0) return '循环：关'
  if (m === 2) return '循环：单曲'
  return '循环：列表'
})

const bufferText = computed(() => {
  const p = state.player
  if (!p.streaming) return ''
  if (p.waiting || (!p.streamOpened && !p.playing)) return '缓冲中…'
  const pct = Math.round((p.bufRatio || 0) * 100)
  if (pct < 100) return `边下边播 ${pct}%`
  return '边下边播'
})

const displayTime = computed(() => {
  const p = state.player
  if (dragging.value) {
    const d = p.duration || 0
    return `${fmtTime((dragVal.value / 1000) * d)} / ${fmtTime(d)}`
  }
  return `${fmtTime(p.position)} / ${fmtTime(p.duration)}`
})
</script>

<template>
  <footer ref="barRef" class="player-bar">
    <div class="left">
      <div class="cover" :class="{ playing: state.player.playing }">
        <Music2 :size="22" :stroke-width="1.8" />
      </div>
      <div class="meta">
        <div class="name" :title="state.player.name">{{ state.player.name || '未在播放' }}</div>
        <div class="sub">
          <span v-if="state.player.err" class="err">{{ state.player.err }}</span>
          <span v-else-if="state.player.streaming" class="stream">
            <LoaderCircle v-if="state.player.waiting || !state.player.streamOpened" :size="12" class="spin" />
            {{ bufferText }}
          </span>
          <span v-else-if="state.player.queue?.length" class="faint">
            队列 {{ (state.player.index ?? -1) + 1 }} / {{ state.player.queue.length }}
          </span>
          <span v-else class="faint">双击歌曲开始播放（未下载的会边下边播）</span>
        </div>
      </div>
    </div>

    <div class="center">
      <div class="controls">
        <button class="icon-btn ctrl-btn" title="上一首" :disabled="!state.player.queue?.length" @click="playerPrev">
          <SkipBack :size="19" :stroke-width="1.9" />
        </button>
        <button class="play-btn" :title="state.player.playing ? '暂停' : '播放'" @click="playerToggle">
          <Pause v-if="state.player.playing" :size="20" :stroke-width="2.2" fill="currentColor" />
          <Play v-else :size="20" :stroke-width="2.2" fill="currentColor" class="play-offset" />
        </button>
        <button class="icon-btn ctrl-btn" title="下一首" :disabled="!state.player.queue?.length" @click="playerNext">
          <SkipForward :size="19" :stroke-width="1.9" />
        </button>
        <button
          class="icon-btn ctrl-btn"
          :class="{ active: state.player.loopMode !== 0 }"
          :title="loopTitle"
          @click="playerToggleLoop"
        >
          <Repeat1 v-if="state.player.loopMode === 2" :size="18" :stroke-width="1.9" />
          <Repeat v-else :size="18" :stroke-width="1.9" />
        </button>
      </div>
      <div class="progress-row">
        <span class="time">{{ displayTime }}</span>
        <input
          class="range progress"
          type="range"
          min="0"
          max="1000"
          :value="progVal"
          :disabled="!state.player.queue?.length"
          :style="{ '--fill': progFill }"
          @input="onProgInput"
          @change="onProgChange"
        />
      </div>
    </div>

    <div class="right">
      <button
        class="icon-btn"
        :class="{ active: state.showLyrics }"
        title="歌词"
        @click="state.showLyrics = !state.showLyrics"
      >
        <MicVocal :size="18" :stroke-width="1.9" />
      </button>
      <button class="icon-btn" :title="state.player.muted ? '取消静音' : '静音'" @click="playerSetMuted(!state.player.muted)">
        <VolumeX v-if="state.player.muted" :size="18" :stroke-width="1.9" />
        <Volume2 v-else :size="18" :stroke-width="1.9" />
      </button>
      <input
        class="range volume"
        type="range"
        min="0"
        max="100"
        :value="localVol"
        :style="{ '--fill': localVol + '%' }"
        @input="onVolInput"
        @change="onVolChange"
      />
      <span class="vol-text">{{ localVol }}</span>
    </div>
  </footer>
</template>

<style scoped>
.player-bar {
  display: flex;
  align-items: center;
  gap: 1.1rem;
  padding: 0.72rem 1.15rem;
  background: linear-gradient(180deg, rgba(24, 28, 41, 0.96), rgba(16, 19, 28, 0.98));
  border-top: 1px solid var(--border);
  box-shadow: 0 -0.7rem 2rem rgba(0, 0, 0, 0.28);
  min-height: 5.3rem;
  z-index: 20;
}
.left { display: flex; align-items: center; gap: 0.72rem; width: 22%; min-width: 13rem; }
.cover {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 3rem;
  height: 3rem;
  flex-shrink: 0;
  border-radius: 0.72rem;
  background: linear-gradient(145deg, rgba(124, 140, 255, 0.24), rgba(154, 108, 255, 0.14));
  border: 1px solid rgba(124, 140, 255, 0.28);
  color: #aab8ff;
  transition: box-shadow 0.2s var(--ease), transform 0.2s var(--ease);
}
.cover.playing {
  box-shadow: 0 0 1.1rem rgba(124, 140, 255, 0.28);
  color: #fff;
  background: var(--grad);
}
.meta { min-width: 0; display: flex; flex-direction: column; gap: 0.2rem; }
.name { font-size: 1rem; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.sub { font-size: 0.8rem; color: var(--text-dim); display: flex; align-items: center; gap: 0.32rem; min-height: 1.1rem; }
.err { color: var(--danger); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.stream { color: var(--accent); display: inline-flex; align-items: center; gap: 0.3rem; }
.center { flex: 1; display: flex; flex-direction: column; gap: 0.35rem; min-width: 0; }
.controls { display: flex; align-items: center; justify-content: center; gap: 0.45rem; }
.ctrl-btn { width: 2.05rem; height: 2.05rem; }
.play-btn {
  width: 2.7rem;
  height: 2.7rem;
  margin: 0 0.2rem;
  border-radius: 50%;
  background: var(--grad);
  color: #fff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 0.3rem 1.1rem var(--accent-glow);
  transition: filter 0.15s var(--ease), transform 0.1s var(--ease), box-shadow 0.15s var(--ease);
}
.play-btn:hover { filter: brightness(1.1); box-shadow: 0 0.4rem 1.4rem var(--accent-glow); }
.play-btn:active { transform: scale(0.94); }
.play-offset { margin-left: 0.12rem; }
.progress-row { display: flex; align-items: center; gap: 0.65rem; }
.time { font-size: 0.8rem; color: var(--text-dim); font-variant-numeric: tabular-nums; white-space: nowrap; min-width: 6.6rem; }
.range {
    --fill: 0%;
    -webkit-appearance: none;
    appearance: none;
    padding: 0;
    height: 1.15rem;
    border: none;
    background: transparent;
    box-shadow: none;
    cursor: pointer;
}
.range:disabled { opacity: 0.45; cursor: default; }
.range::-webkit-slider-runnable-track {
    height: 0.34rem;
    border-radius: 1rem;
    background: linear-gradient(
        to right,
        var(--accent) 0%,
        var(--accent-2) var(--fill),
        rgba(148, 163, 184, 0.18) var(--fill),
        rgba(148, 163, 184, 0.18) 100%
    );
}
.range::-webkit-slider-thumb {
    -webkit-appearance: none;
    appearance: none;
    width: 0.82rem;
    height: 0.82rem;
    margin-top: -0.24rem;
    border-radius: 50%;
    background: #fff;
    box-shadow: 0 0 0 0.22rem var(--accent-soft), 0 0.1rem 0.4rem rgba(0, 0, 0, 0.4);
    transition: transform 0.12s var(--ease);
}
.range:hover::-webkit-slider-thumb { transform: scale(1.12); }
.progress { flex: 1; }
.right { display: flex; align-items: center; gap: 0.35rem; }
.volume { width: 5.2rem; }
.vol-text { font-size: 0.8rem; color: var(--text-dim); width: 1.9rem; text-align: right; font-variant-numeric: tabular-nums; }
.spin { animation: spin 0.9s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }

@media (max-width: 768px) {
  .player-bar {
    position: fixed;
    left: calc(env(safe-area-inset-left) + 0.6rem);
    right: calc(env(safe-area-inset-right) + 0.6rem);
    bottom: calc(env(safe-area-inset-bottom) + 0.6rem);
    z-index: 30;
    flex-shrink: 0;
    margin: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'left right'
      'center center';
    align-items: center;
    gap: 0.4rem 0.5rem;
    min-height: 0;
    padding: 0.55rem 0.75rem;
    background: linear-gradient(180deg, rgba(28, 32, 47, 0.92), rgba(16, 19, 28, 0.96));
    border-top: none;
    border: 1px solid var(--border-strong);
    border-radius: 1rem;
    backdrop-filter: blur(1rem);
    -webkit-backdrop-filter: blur(1rem);
    box-shadow:
      0 0.8rem 2rem rgba(0, 0, 0, 0.5),
      0 0 0 1px rgba(255, 255, 255, 0.03) inset;
  }
  .left {
    grid-area: left;
    width: auto;
    min-width: 0;
    gap: 0.55rem;
  }
  .cover {
    width: 2.5rem;
    height: 2.5rem;
    border-radius: 0.6rem;
  }
  .meta { flex: 1; }
  .name { font-size: 0.95rem; }
  .sub { font-size: 0.76rem; }
  .center {
    grid-area: center;
    flex: none;
    width: 100%;
    min-width: 0;
    gap: 0.2rem;
  }
  .controls { gap: 0.6rem; }
  .ctrl-btn {
    width: 2.6rem;
    height: 2.6rem;
    min-width: 44px;
    min-height: 44px;
  }
  .play-btn {
    width: 3.05rem;
    height: 3.05rem;
    min-width: 48px;
    min-height: 48px;
    margin: 0 0.1rem;
    box-shadow:
      0 0 0 0.25rem rgba(124, 140, 255, 0.15),
      0 0.4rem 1.2rem var(--accent-glow);
  }
  .progress-row {
    flex-direction: row;
    align-items: center;
    gap: 0.45rem;
  }
  .time {
    min-width: 5.8rem;
    text-align: left;
    font-size: 0.74rem;
  }
  .range {
    flex: 1;
    height: 1.8rem;
    min-width: 0;
  }
  .range::-webkit-slider-thumb {
    width: 1.05rem;
    height: 1.05rem;
    margin-top: -0.36rem;
  }
  .progress {
    width: auto;
    min-width: 0;
  }
  .right {
    grid-area: right;
    width: auto;
    justify-content: flex-end;
    gap: 0.15rem;
  }
  .volume, .vol-text { display: none; }
}
</style>
