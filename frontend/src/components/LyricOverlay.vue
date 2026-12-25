<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { ComponentPublicInstance } from 'vue'
import { Download, X, MicVocal, Music2 } from 'lucide-vue-next'
import { state, downloadCurrentLyric } from '../state'

const listRef = ref<HTMLElement | null>(null)
const lineRefs = ref<Record<number, HTMLElement | null>>({})

const lines = computed(() => state.lyrics.lines ?? [])
const currentLine = computed(() => state.player.lyricIndex)
const untimed = computed(() => state.lyrics.untimed)

function setLineRef(i: number, el: Element | ComponentPublicInstance | null) {
  if (el && el instanceof HTMLElement) lineRefs.value[i] = el
}

watch(
  () => currentLine.value,
  async (idx) => {
    if (idx == null || idx < 0) return
    await nextTick()
    const el = lineRefs.value[idx]
    const box = listRef.value
    if (el && box) {
      const target = el.offsetTop - box.clientHeight / 2 + el.clientHeight / 2
      box.scrollTo({ top: Math.max(0, target), behavior: 'smooth' })
    }
  },
)

function chars(line: string): string[] {
  return Array.from(line)
}

function isSung(lineIdx: number, charIdx: number): boolean {
  if (lineIdx !== currentLine.value) return false
  if (untimed.value) return false
  return charIdx < Math.floor(state.player.lyricSung || 0)
}

function isCurrent(i: number): boolean {
  return !untimed.value && i === currentLine.value
}

const modeLabel = computed(() => {
  const m = state.lyrics.mode
  if (m === 'orig') return '原文'
  if (m === 'trans') return '译文'
  return '双语'
})

const hasRealLines = computed(() => {
  if (lines.value.length === 0) return false
  return !(lines.value.length === 1 && lines.value[0].startsWith('（这首没有歌词'))
})
</script>

<template>
  <div v-if="state.showLyrics" class="lyric-panel" @click.stop>
    <div class="lyric-head">
      <span class="head-icon"><MicVocal :size="16" :stroke-width="1.9" /></span>
      <span class="title">{{ state.lyrics.title || state.player.name || '歌词' }}</span>
      <span class="badge" v-if="hasRealLines">{{ modeLabel }}</span>
      <span class="badge" v-if="untimed">纯文本</span>
      <span class="spacer"></span>
      <button
        v-if="state.player.queue?.length && !state.player.queueLocalOnly"
        class="btn sm"
        title="只下载这首歌的歌词"
        :disabled="state.downloadRunning"
        @click="downloadCurrentLyric"
      >
        <Download :size="13" />
        下载歌词
      </button>
      <button class="icon-btn close-btn" title="关闭歌词" @click="state.showLyrics = false">
        <X :size="16" />
      </button>
    </div>
    <div class="lyric-body">
      <div ref="listRef" class="lyric-list">
        <template v-if="hasRealLines">
          <div
            v-for="(line, i) in lines"
            :key="i"
            :ref="(el) => setLineRef(i, el)"
            class="lyric-line"
            :class="{ current: isCurrent(i) }"
          >
            <span v-for="(ch, ci) in chars(line)" :key="ci" :class="{ sung: isSung(i, ci) }">{{ ch }}</span>
          </div>
        </template>
        <div v-else class="empty">
          <Music2 :size="30" :stroke-width="1.6" class="empty-icon" />
          <span>还没有歌词 —— 下载时勾上「同时下载歌词」，或点右上角「下载歌词」</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lyric-panel {
  position: fixed;
  right: 1.15rem;
  bottom: 6.1rem;
  width: min(35rem, 48vw);
  height: min(27rem, 55vh);
  background: linear-gradient(180deg, rgba(26, 30, 45, 0.95), rgba(16, 19, 29, 0.96));
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg), 0 0 0 1px rgba(255, 255, 255, 0.03) inset;
  display: flex;
  flex-direction: column;
  z-index: 40;
  backdrop-filter: blur(1.2rem);
  -webkit-backdrop-filter: blur(1.2rem);
  animation: panelIn 0.2s var(--ease);
  overflow: hidden;
}
.lyric-head {
  display: flex;
  align-items: center;
  gap: 0.48rem;
  padding: 0.72rem 0.9rem;
  border-bottom: 1px solid var(--border);
  background: rgba(255, 255, 255, 0.015);
}
.head-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.85rem;
  height: 1.85rem;
  border-radius: 0.48rem;
  background: var(--accent-soft);
  color: var(--accent);
  flex-shrink: 0;
}
.title { font-size: 0.95rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.spacer { flex: 1; }
.badge {
  font-size: 0.72rem;
  padding: 0.1rem 0.45rem;
  border-radius: 0.35rem;
  background: var(--accent-soft);
  color: var(--accent);
  flex-shrink: 0;
}
.close-btn { width: 1.85rem; height: 1.85rem; }
.lyric-body { position: relative; flex: 1; min-height: 0; display: flex; }
.lyric-body::before, .lyric-body::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  height: 2.2rem;
  pointer-events: none;
  z-index: 2;
}
.lyric-body::before { top: 0; background: linear-gradient(180deg, rgba(20, 24, 36, 0.95), transparent); }
.lyric-body::after { bottom: 0; background: linear-gradient(0deg, rgba(16, 19, 29, 0.95), transparent); }
.lyric-list {
  flex: 1;
  overflow: auto;
  padding: 2.4rem 1.6rem;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
  text-align: center;
}
.lyric-line {
  color: var(--text-faint);
  font-size: 1rem;
  line-height: 1.55;
  transition: color 0.18s var(--ease), font-size 0.18s var(--ease), transform 0.18s var(--ease);
  word-break: break-word;
}
.lyric-line.current {
  color: #fff;
  font-size: 1.24rem;
  font-weight: 650;
  letter-spacing: 0.01em;
  text-shadow: 0 0 1.2rem rgba(124, 140, 255, 0.35);
}
.lyric-line.current .sung { color: var(--accent); }
.empty {
  margin: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.65rem;
  color: var(--text-faint);
  font-size: 0.92rem;
  line-height: 1.6;
  max-width: 24rem;
}
.empty-icon { opacity: 0.5; }

@media (max-width: 768px) {
  .lyric-panel {
    inset: 0;
    width: 100%;
    height: 100dvh;
    max-height: none;
    border: none;
    border-radius: 0;
    padding-top: env(safe-area-inset-top);
    padding-bottom: env(safe-area-inset-bottom);
    z-index: 45;
  }
  .lyric-head {
    flex-wrap: wrap;
    gap: 0.45rem;
    padding: 0.75rem 0.85rem;
  }
  .title {
    flex: 1 1 55%;
    min-width: 0;
  }
  .spacer { display: none; }
  .close-btn {
    width: 2.75rem;
    height: 2.75rem;
    min-width: 44px;
    min-height: 44px;
    margin-left: auto;
  }
  .lyric-head .btn.sm {
    min-height: 44px;
    height: auto;
  }
  .lyric-list { padding: 2rem 1rem; }
  .lyric-line.current { font-size: 1.15rem; }
  .empty { max-width: none; padding: 0 0.5rem; }
}
</style>
