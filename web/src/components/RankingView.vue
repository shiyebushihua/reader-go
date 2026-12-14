<script setup lang="ts">
import { ref, computed, nextTick, onMounted, onActivated, onDeactivated, onUnmounted } from 'vue'
import { Flame, RefreshCw, Search, LoaderCircle, AlertCircle, Sparkles, X, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { api, message } from '../api'
import type { RankingPlatformMeta, RankingResponse, RankingItem } from '../types'
import BookCover from './BookCover.vue'

defineOptions({ name: 'RankingView' })

const platforms = ref<RankingPlatformMeta[]>([])
const activePlatform = ref('weread')
const activeBoard = ref('rising')
const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const data = ref<RankingResponse | null>(null)
const filterText = ref('')
const brokenCovers = ref<Record<string, boolean>>({})
const boardKey = computed(() => JSON.stringify([activePlatform.value, activeBoard.value]))
const cache = new Map<string, { data: RankingResponse | null; query: string; top: number }>()
const lastBoard = new Map<string, string>()
const strip = ref<HTMLElement>()
const filterInput = ref<HTMLInputElement>()
const canLeft = ref(false)
const canRight = ref(false)
let requestId = 0
let active = false
let scrollTop = 0
let frame = 0

function measureStrip() {
  const el = strip.value
  canLeft.value = !!el && el.scrollLeft > 1
  canRight.value = !!el && el.scrollWidth - el.clientWidth - el.scrollLeft > 1
}

function slide(direction: number) {
  const el = strip.value
  if (el) el.scrollBy({ left: direction * el.clientWidth * 0.75, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}

function revealBoard() {
  const row = strip.value
  const button = row?.querySelector<HTMLElement>('[aria-pressed="true"]')
  if (button && row) {
    const offset = button.getBoundingClientRect().left - row.getBoundingClientRect().left
    if (offset < 0 || offset + button.offsetWidth > row.clientWidth) row.scrollLeft += offset - (row.clientWidth - button.offsetWidth) / 2
  }
  measureStrip()
}

// App 在 hashchange 时先归零，不能在 deactivated 里读取窗口位置。
function rememberScroll() {
  if (!frame && location.hash.split('?')[0] === '#/ranking') scrollTop = window.scrollY
}
function restore(top: number) {
  scrollTop = top
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    frame = 0
    if (!active) return
    revealBoard()
    window.scrollTo({ top, behavior: 'instant' })
  })
}
function detach() {
  active = false
  cancelAnimationFrame(frame)
  frame = 0
  window.removeEventListener('scroll', rememberScroll)
  window.removeEventListener('resize', measureStrip)
}
onActivated(() => {
  active = true
  window.addEventListener('scroll', rememberScroll, { passive: true })
  window.addEventListener('resize', measureStrip)
  restore(scrollTop)
})
onDeactivated(detach)
onUnmounted(detach)

const currentPlatformMeta = computed(() =>
  platforms.value.find(p => p.id === activePlatform.value) || platforms.value[0] || null
)

const filteredItems = computed(() => {
  const items = data.value?.items || []
  const q = filterText.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(it => [it.title, it.author, it.category, it.intro].some(value => value?.toLowerCase().includes(q)))
})

const updatedLabel = computed(() => {
  if (!data.value?.updatedAt) return ''
  const date = new Date(data.value.updatedAt)
  return Number.isFinite(date.getTime()) ? date.toLocaleString('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }) : ''
})

async function loadMeta() {
  loading.value = true
  error.value = ''
  try {
    const res = await api<{ platforms: RankingPlatformMeta[] }>('/rankings/meta')
    platforms.value = res.platforms || []
    const platform = currentPlatformMeta.value
    if (!platform) return
    activePlatform.value = platform.id
    if (!platform.boards.some(b => b.id === activeBoard.value)) activeBoard.value = platform.boards[0]?.id || ''
    await nextTick()
    revealBoard()
    void fetchBoard()
  } catch (e) {
    error.value = `加载榜单目录失败：${message(e)}`
  } finally {
    if (!platforms.value.length || !activeBoard.value) loading.value = false
  }
}

async function fetchBoard(forceRefresh = false) {
  const request = ++requestId
  if (!activePlatform.value || !activeBoard.value) {
    loading.value = refreshing.value = false
    return
  }
  refreshing.value = !!data.value
  loading.value = !data.value
  error.value = ''
  try {
    const params = new URLSearchParams({
      platform: activePlatform.value,
      board: activeBoard.value
    })
    if (forceRefresh) params.set('refresh', '1')
    const response = await api<RankingResponse>(`/rankings?${params.toString()}`)
    if (request !== requestId) return
    if (!response || (!response.items?.length && data.value?.items?.length)) throw new Error('未返回榜单数据')
    data.value = response
    brokenCovers.value = {}
  } catch (e) {
    if (request === requestId) error.value = message(e)
  } finally {
    if (request === requestId) loading.value = refreshing.value = false
  }
}

function switchBoard(platform: string, board: string) {
  if (platform === activePlatform.value && board === activeBoard.value) return
  lastBoard.set(activePlatform.value, activeBoard.value)
  cache.set(boardKey.value, { data: data.value, query: filterText.value, top: scrollTop })
  activePlatform.value = platform
  activeBoard.value = board
  const saved = cache.get(boardKey.value)
  filterText.value = saved?.query ?? ''
  data.value = saved?.data ?? null
  error.value = ''
  brokenCovers.value = {}
  restore(saved?.top ?? 0)
  void fetchBoard()
}

function clearFilter() {
  filterText.value = ''
  filterInput.value?.focus()
}

function searchBook(item: RankingItem) {
  const title = (item.searchTitle || item.title || '').trim()
  if (!title) return
  rememberScroll()
  location.hash = `/search?q=${encodeURIComponent(title)}&auto=1`
}

function onCoverError(key: string) {
  brokenCovers.value[key] = true
}

onMounted(loadMeta)
</script>

<template>
  <header class="page-header ranking-page-header">
    <div>
      <h1>排行榜</h1>
      <p class="muted ranking-subtitle">选择平台和榜单，点击书籍按书名搜索。</p>
    </div>
    <Flame class="header-symbol" :size="38" :stroke-width="1.2" />
  </header>

  <section v-if="platforms.length" class="panel ranking-toolbar">
    <div class="ranking-platform-row" role="group" aria-label="选择榜单平台">
      <button
        v-for="p in platforms"
        :key="p.id"
        type="button"
        :aria-pressed="activePlatform === p.id"
        :class="['ranking-platform-tab', { active: activePlatform === p.id }]"
        @click="activePlatform !== p.id && switchBoard(p.id, lastBoard.get(p.id) ?? p.boards[0]?.id ?? '')"
      >
        {{ p.name }}
      </button>
    </div>

    <div class="ranking-subbar">
      <div v-if="activeBoard" class="board-strip">
      <div ref="strip" class="ranking-board-pills" role="group" aria-label="选择子榜单" @scroll.passive="measureStrip">
        <button
          v-for="b in currentPlatformMeta?.boards || []"
          :key="b.id"
          type="button"
          :aria-pressed="activeBoard === b.id"
          :class="['ranking-board-pill', { active: activeBoard === b.id }]"
          @click="switchBoard(activePlatform, b.id)"
        >
          {{ b.name }}
        </button>
      </div>
      <div v-if="canLeft || canRight" class="strip-hint">
        <button type="button" :disabled="!canLeft" aria-label="向左滚动榜单" @click="slide(-1)"><ChevronLeft :size="16" /></button>
        横滑查看更多
        <button type="button" :disabled="!canRight" aria-label="向右滚动榜单" @click="slide(1)"><ChevronRight :size="16" /></button>
      </div>
      </div>

      <div v-if="activeBoard" class="ranking-tools-right">
        <div class="board-summary" role="status">
          <strong>{{ data?.boardName || currentPlatformMeta?.boards.find(b => b.id === activeBoard)?.name }}</strong>
          <span v-if="data">{{ filteredItems.length }} 本{{ data.cached ? ' · 缓存' : '' }}</span>
          <time v-if="updatedLabel" :datetime="data?.updatedAt">更新于 {{ updatedLabel }}</time>
        </div>
        <div class="ranking-filter-box">
          <Search :size="14" class="ranking-filter-icon" />
          <input
            v-model="filterText"
            ref="filterInput"
            @keydown.esc="!$event.isComposing && clearFilter()"
            type="text"
            placeholder="榜内筛选…"
            aria-label="在当前榜单中筛选"
          />
          <button
            v-if="filterText"
            type="button"
            class="ranking-filter-clear"
            aria-label="清空筛选"
            @click="clearFilter"
          >
            <X :size="13" />
          </button>
        </div>

        <button
          type="button"
          class="ranking-refresh-btn"
          :disabled="loading || refreshing"
          :title="updatedLabel ? `${updatedLabel}，点击强制刷新` : '刷新榜单'"
          @click="fetchBoard(true)"
        >
          <RefreshCw :size="14" :class="{ spin: refreshing }" />
          <span>{{ refreshing ? '刷新中' : '刷新' }}</span>
        </button>
      </div>
    </div>
  </section>

  <div v-if="error" class="error ranking-error" role="alert">
    <AlertCircle :size="16" />
    <span>{{ data ? '更新失败，保留上次榜单。' : '' }}{{ error }}</span>
    <button type="button" class="text-button" @click="platforms.length ? fetchBoard(true) : loadMeta()">重试</button>
  </div>

  <div v-if="loading && !data" class="ranking-loading" role="status">
    <LoaderCircle :size="28" class="spin" />
    <p class="muted">正在拉取最新榜单…</p>
  </div>

  <div v-else-if="!activeBoard || !platforms.length" v-show="!error" class="empty ranking-empty">
    <p>暂无可用榜单。</p>
    <button type="button" class="secondary" @click="loadMeta">重新加载目录</button>
  </div>
  <div v-else-if="!filteredItems.length" v-show="!error || !!data" class="empty ranking-empty">
    <Sparkles :size="36" />
    <p class="muted">{{ filterText ? '当前筛选条件下没有匹配书籍。' : '暂无榜单数据，请点击刷新重试。' }}</p>
    <button v-if="filterText" class="secondary" type="button" @click="clearFilter">清除筛选</button>
  </div>

  <section v-else class="ranking-grid" :class="{ 'is-loading': loading }">
    <article
      v-for="item in filteredItems"
      :key="`${activePlatform}:${activeBoard}:${item.rank}:${item.title}`"
      class="ranking-card"
      tabindex="0"
      role="button"
      :aria-label="`搜索《${item.searchTitle || item.title}》`"
      @click="searchBook(item)"
      @keydown.enter.prevent="searchBook(item)"
      @keydown.space.prevent="searchBook(item)"
    >
      <div class="ranking-cover-wrap">
        <span
          :class="[
            'ranking-rank-badge',
            item.rank === 1 ? 'top-1' : item.rank === 2 ? 'top-2' : item.rank === 3 ? 'top-3' : ''
          ]"
        >
          {{ item.rank }}
        </span>
        <img
          v-if="item.cover && !brokenCovers[`${item.rank}:${item.title}`]"
          :src="item.cover"
          :alt="item.title"
          loading="lazy"
          referrerpolicy="no-referrer"
          class="ranking-cover-img"
          @error="onCoverError(`${item.rank}:${item.title}`)"
        />
        <BookCover v-else :title="item.title" kind="online" :index="item.rank" />
      </div>

      <div class="ranking-card-body">
        <div class="ranking-title-row">
          <h3 class="ranking-book-title" :title="item.title">{{ item.title }}</h3>
          <span v-if="item.score" class="ranking-score-pill">{{ item.score }}</span>
        </div>

        <div class="ranking-meta-row">
          <span v-if="item.author" class="ranking-author">{{ item.author }}</span>
          <span v-if="item.category" class="ranking-cat-pill">{{ item.category }}</span>
        </div>

        <div v-if="item.intro" class="ranking-intro">{{ item.intro }}</div>

        <div class="ranking-card-foot">
          <span class="ranking-metric">{{ item.metric }}</span>
          <span class="ranking-search-cta">
            <Search :size="13" />
            搜书阅读
          </span>
        </div>
      </div>
    </article>
  </section>
</template>

<style scoped>
.ranking-page-header {
  margin-bottom: 14px;
}

.ranking-page-header h1 {
  font-size: 24px;
  line-height: 1.25;
  margin: 0;
}

.ranking-subtitle {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.45;
}

.ranking-toolbar {
  padding: 14px 16px;
  border-radius: 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 14px;
  width: 100%;
  max-width: 100%;
  box-sizing: border-box;
}

.ranking-platform-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  border-bottom: 1px solid var(--line);
  padding-bottom: 10px;
}

.ranking-platform-tab {
  appearance: none;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--ink);
  padding: 6px 14px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
  text-align: center;
  transition: border-color var(--transition-fast), background-color var(--transition-fast);
}

.ranking-platform-tab:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.ranking-platform-tab.active {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface);
}

.ranking-subbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  min-width: 0;
}

.ranking-board-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.ranking-board-pills::-webkit-scrollbar {
  display: none;
}

.ranking-board-pill {
  appearance: none;
  flex-shrink: 0;
  white-space: nowrap;
  border: 1px solid transparent;
  background: color-mix(in srgb, var(--ink) 5%, transparent);
  color: var(--muted);
  padding: 5px 11px;
  border-radius: 8px;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color var(--transition-fast), background-color var(--transition-fast);
}

.ranking-board-pill:hover {
  color: var(--ink);
  background: color-mix(in srgb, var(--ink) 9%, transparent);
}

.ranking-board-pill.active {
  color: var(--ink);
  background: var(--accent-light);
  border-color: var(--accent);
  font-weight: 600;
}

.ranking-tools-right {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.ranking-filter-box {
  position: relative;
  display: flex;
  align-items: center;
}

.ranking-filter-icon {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}

.ranking-filter-box input {
  width: 150px;
  padding: 5px 26px 5px 28px;
  font-size: 12.5px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--ink);
}

.ranking-filter-clear {
  position: absolute;
  right: 6px;
  background: transparent;
  border: none;
  color: var(--muted);
  cursor: pointer;
  display: flex;
  align-items: center;
  padding: 2px;
}

.ranking-refresh-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--muted);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}

.ranking-refresh-btn:hover:not(:disabled) {
  color: var(--ink);
  border-color: var(--accent);
}

.ranking-error {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
}

.ranking-loading,
.ranking-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 56px 16px;
  gap: 10px;
}

.ranking-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  width: 100%;
  max-width: 100%;
  box-sizing: border-box;
  transition: opacity 0.15s ease;
}

.ranking-grid.is-loading {
  opacity: 0.55;
  pointer-events: none;
}

.ranking-card {
  position: relative;
  display: flex;
  align-items: stretch;
  gap: 12px;
  padding: 12px;
  min-width: 0;
  width: 100%;
  max-width: 100%;
  box-sizing: border-box;
  overflow-wrap: anywhere;
  border-radius: 16px;
  border: 1px solid var(--line);
  background: var(--surface);
  box-shadow: var(--shadow-card);
  cursor: pointer;
  -webkit-text-size-adjust: 100%;
  text-size-adjust: 100%;
  transition: transform 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
}

.ranking-card:hover,
.ranking-card:focus-visible {
  transform: translateY(-2px);
  border-color: var(--accent);
  box-shadow: 0 8px 22px rgba(0, 0, 0, 0.06);
  outline: none;
}

.ranking-cover-wrap {
  position: relative;
  width: 70px;
  height: 96px;
  flex-shrink: 0;
  border-radius: 8px;
  overflow: hidden;
  background: color-mix(in srgb, var(--ink) 6%, transparent);
}

.ranking-rank-badge {
  position: absolute;
  top: 4px;
  left: 4px;
  z-index: 2;
  min-width: 20px;
  height: 20px;
  padding: 0 5px;
  border-radius: 5px;
  background: var(--ink);
  color: var(--surface);
  font-size: 12px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  backdrop-filter: blur(4px);
}

.ranking-rank-badge:is(.top-1, .top-2, .top-3) {
  background: var(--surface);
  color: var(--ink);
  border-bottom: 3px solid var(--accent);
  min-width: 26px;
  height: 26px;
  font-size: 15px;
}

.ranking-cover-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.ranking-cover-wrap :deep(.book-cover) {
  width: 100%;
  height: 100%;
  min-height: 0;
  padding: 24px 6px 8px;
  display: flex;
  flex-direction: column;
  justify-content: flex-start;
  align-items: flex-start;
  gap: 6px;
}

.ranking-cover-wrap :deep(.cover-kind-tag) {
  display: none;
}

.ranking-cover-wrap :deep(.cover-title) {
  font-size: 11px;
  line-height: 1.3;
  font-weight: 700;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.ranking-cover-wrap :deep(.cover-accent-line) {
  width: 18px;
  height: 2px;
  margin-top: auto;
}

.ranking-card-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ranking-title-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 6px;
}

.ranking-book-title {
  margin: 0;
  flex: 1;
  min-width: 0;
  font-size: 14.5px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--ink);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.ranking-score-pill {
  max-width: 46%;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--accent-light);
  color: var(--ink);
}

.ranking-meta-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  min-width: 0;
  font-size: 11.5px;
  line-height: 1.35;
  color: var(--muted);
}

.ranking-author {
  font-weight: 500;
  color: var(--ink);
  font-size: 13px;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ranking-cat-pill {
  max-width: 100%;
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 5px;
  background: color-mix(in srgb, var(--ink) 6%, transparent);
  color: var(--muted);
}

.ranking-intro {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
  max-height: 2.9em;
  color: var(--muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
  word-break: break-word;
  -webkit-text-size-adjust: 100%;
  text-size-adjust: 100%;
}

.ranking-card-foot {
  margin-top: auto;
  padding-top: 4px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  font-size: 11.5px;
}

.ranking-metric {
  flex: 1;
  min-width: 0;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ranking-search-cta {
  flex-shrink: 0;
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--accent);
  padding: 3px 9px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--accent) 10%, transparent);
  transition: background 0.15s ease;
}

.ranking-card:hover .ranking-search-cta {
  background: var(--ink);
  color: var(--surface);
}

@media (max-width: 820px) {
  .ranking-page-header {
    margin-bottom: 12px;
  }
  .ranking-page-header h1 {
    font-size: 21px;
  }
  .ranking-toolbar {
    padding: 12px;
    border-radius: 16px;
  }
  .ranking-platform-row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(84px, 100%), 1fr));
  }
  .ranking-platform-tab {
    padding: 7px 6px;
    font-size: 12.5px;
  }
  .ranking-board-pills {
    width: 100%;
    flex-wrap: nowrap;
    overflow-x: auto;
    scrollbar-width: none;
    -webkit-overflow-scrolling: touch;
    gap: 5px;
    padding-bottom: 2px;
  }
  .ranking-board-pill {
    padding: 5px 9px;
    font-size: 12px;
  }
  .ranking-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }
  .ranking-card {
    padding: 11px;
    gap: 10px;
    border-radius: 14px;
  }
  .ranking-cover-wrap {
    width: 64px;
    height: 88px;
  }
  .ranking-book-title {
    font-size: 14px;
    line-height: 1.32;
  }
  .ranking-score-pill {
    font-size: 10.5px;
    padding: 1px 6px;
  }
  .ranking-intro {
    font-size: 11.5px;
    line-height: 1.4;
    max-height: 2.8em;
  }
  .ranking-tools-right {
    width: 100%;
    margin-left: 0;
  }
  .ranking-filter-box {
    flex: 1;
    min-width: 0;
  }
  .ranking-filter-box input {
    width: 100%;
  }
}
.ranking-toolbar, .ranking-card, .ranking-subtitle, .ranking-error, .ranking-empty {
  --rank-secondary: color-mix(in srgb, var(--ink) 38%, var(--muted));
}
.ranking-subtitle, .ranking-toolbar button:not(.active), .ranking-filter-box input::placeholder,
.ranking-cat-pill, .ranking-intro, .ranking-metric, .ranking-empty .muted { color: var(--rank-secondary); }
.ranking-platform-tab { white-space: normal; overflow-wrap: anywhere; }
.ranking-search-cta { color: var(--ink); background: var(--accent-light); }
.ranking-error { flex-wrap: wrap; color: var(--ink); background: var(--surface); border-left: 4px solid var(--danger); overflow-wrap: anywhere; }
.ranking-toolbar button, .ranking-error button, .ranking-filter-box input { min-height: 40px; }
.ranking-filter-clear { width: 40px; right: 0; justify-content: center; }
.ranking-filter-box input { padding-right: 40px; min-width: 0; }
.ranking-toolbar :focus-visible, .ranking-error button:focus-visible, .ranking-card:focus-visible {
  outline: 2px solid var(--accent); outline-offset: 2px;
}
.ranking-toolbar .ranking-board-pill:focus-visible { outline-offset: -3px; }
.board-strip { width: 100%; min-width: 0; }
.strip-hint { display: flex; align-items: center; justify-content: flex-end; gap: 8px; font-size: 12px; color: var(--rank-secondary); }
.strip-hint button { width: 40px; padding: 4px; background: var(--paper); border: 1px solid var(--line); border-radius: var(--radius-sm); }
.ranking-tools-right { width: 100%; flex-wrap: wrap; }
.board-summary { flex: 1; min-width: 0; display: flex; gap: 4px 12px; align-items: baseline; flex-wrap: wrap; font-size: 13px; color: var(--rank-secondary); overflow-wrap: anywhere; }
.board-summary strong { font-size: 16px; color: var(--ink); }
@media (max-width: 820px) {
  .board-summary { flex-basis: 100%; }
  .ranking-filter-box input { font-size: 16px; }
}
@media (prefers-reduced-motion: reduce) {
  .ranking-card, .ranking-toolbar button, .ranking-search-cta { transition: none; transform: none; }
}
</style>
