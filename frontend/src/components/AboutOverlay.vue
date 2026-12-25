<script setup lang="ts">
import { X, Music2 } from 'lucide-vue-next'
import { state } from '../state'
</script>

<template>
  <div class="overlay-backdrop" @click.self="state.showAbout = false">
    <div class="panel about-panel">
      <div class="panel-head">
        <span>关于乐音乐</span>
        <button class="icon-btn" @click="state.showAbout = false"><X :size="17" /></button>
      </div>
      <div class="panel-body about-body">
        <div class="logo-wrap">
          <span class="logo-glow"></span>
          <span class="logo-tile"><Music2 :size="34" :stroke-width="1.9" /></span>
        </div>
        <div class="name-row">
          <span class="name">乐音乐</span>
          <span class="ver">v{{ state.info.version }}</span>
        </div>
        <div class="desc">多音源音乐搜索、边下边播</div>
        <div class="sources">
          <span class="src">酷我</span>
          <span class="src">网易云</span>
          <span class="src">酷狗</span>
          <span class="src">QQ音乐</span>
          <span class="src">音乐库</span>
        </div>
        <div class="note">
          本工具不提供内容、内容版权归各平台所有、请仅用于个人学习、试听
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.about-panel { width: min(31rem, 84vw); }
.about-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 0.55rem;
  padding: 1.9rem 1.7rem 1.6rem;
}
.logo-wrap { position: relative; display: inline-flex; margin-bottom: 0.35rem; }
.logo-glow {
  position: absolute;
  inset: -0.75rem;
  border-radius: 2rem;
  background: radial-gradient(circle, rgba(124, 140, 255, 0.35), transparent 68%);
  filter: blur(0.4rem);
}
.logo-tile {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 4.7rem;
  height: 4.7rem;
  border-radius: 1.25rem;
  background: var(--grad);
  color: #fff;
  box-shadow: 0 0.7rem 1.8rem var(--accent-glow), 0 0 0 1px rgba(255, 255, 255, 0.12) inset;
}
.name-row { display: flex; align-items: baseline; gap: 0.5rem; }
.name { font-size: 1.45rem; font-weight: 700; letter-spacing: 0.02em; }
.ver {
  font-size: 0.78rem;
  color: var(--text-dim);
  padding: 0.1rem 0.48rem;
  border-radius: 1rem;
  background: var(--bg-elev-2);
  border: 1px solid var(--border);
  font-variant-numeric: tabular-nums;
}
.desc { font-size: 0.94rem; color: var(--text-dim); }
.sources { display: flex; flex-wrap: wrap; justify-content: center; gap: 0.35rem; margin: 0.2rem 0; }
.src {
  font-size: 0.76rem;
  color: var(--text-dim);
  padding: 0.16rem 0.55rem;
  border-radius: 1rem;
  background: var(--bg-elev-2);
  border: 1px solid var(--border);
}
.note {
  font-size: 0.8rem;
  line-height: 1.65;
  color: var(--text-faint);
  text-align: left;
  margin-top: 0.45rem;
  padding-top: 0.85rem;
  border-top: 1px solid var(--border);
}

@media (max-width: 768px) {
  .about-panel { width: 100%; }
  .about-body { padding: 1.4rem 1rem 1.2rem; }
}
</style>
