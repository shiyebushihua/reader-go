<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { Flame, RefreshCw, Search, LoaderCircle, AlertCircle, Sparkles, X } from 'lucide-vue-next'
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

const currentPlatformMeta = computed(() =>
  platforms.value.find(p => p.id === activePlatform.value) || platforms.value[0] || null
)

const filteredItems = computed(() => {
  const items = data.value?.items || []
  const q = filterText.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(it =>
    it.title.toLowerCase().includes(q) ||
    it.author.toLowerCase().includes(q) ||
    it.category.toLowerCase().includes(q) ||
    it.intro.toLowerCase().includes(q)
  )
})

const updatedLabel = computed(() => {
  if (!data.value?.updatedAt) return ''
  try {
    const d = new Date(data.value.updatedAt)
    const hh = String(d.getHours()).padStart(2, '0')
    const mm = String(d.getMinutes()).padStart(2, '0')
    return `${hh}:${mm} 更新`
  } catch {
    return ''
  }
})

async function loadMeta() {
  try {
    const res = await api<{ platforms: RankingPlatformMeta[] }>('/rankings/meta')
    platforms.value = res.platforms || []
    if (platforms.value.length && !platforms.value.some(p => p.id === activePlatform.value)) {
      activePlatform.value = platforms.value[0].id
      activeBoard.value = platforms.value[0].boards[0]?.id || ''
    }
  } catch (e) {
    error.value = `加载榜单目录失败：${message(e)}`
  }
}

async function fetchBoard(forceRefresh = false) {
  if (!activePlatform.value || !activeBoard.value) return
  if (forceRefresh) refreshing.value = true
  else loading.value = true
  error.value = ''
  try {
    const params = new URLSearchParams({
      platform: activePlatform.value,
      board: activeBoard.value
    })
    if (forceRefresh) params.set('refresh', '1')
    data.value = await api<RankingResponse>(`/rankings?${params.toString()}`)
    brokenCovers.value = {}
  } catch (e) {
    error.value = message(e)
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function selectPlatform(platformId: string) {
  if (activePlatform.value === platformId) return
  activePlatform.value = platformId
  const p = platforms.value.find(item => item.id === platformId)
  activeBoard.value = p?.boards[0]?.id || ''
  filterText.value = ''
  void fetchBoard(false)
}

function selectBoard(boardId: string) {
  if (activeBoard.value === boardId) return
  activeBoard.value = boardId
  filterText.value = ''
  void fetchBoard(false)
}

function searchBook(item: RankingItem) {
  const title = (item.searchTitle || item.title || '').trim()
  if (!title) return
  location.hash = `/search?q=${encodeURIComponent(title)}&auto=1`
}

function onCoverError(key: string) {
  brokenCovers.value[key] = true
}

onMounted(async () => {
  await loadMeta()
  await fetchBoard(false)
})
</script>

<template>
  <header class="page-header ranking-page-header">
    <div>
      <h1>排行榜</h1>
      <p class="muted ranking-subtitle">聚合微信读书、书旗小说与豆瓣读书热门榜单，点击书籍直接搜书阅读</p>
    </div>
    <Flame class="header-symbol" :size="38" :stroke-width="1.2" />
  </header>

  <section class="panel ranking-toolbar">
    <div class="ranking-platform-row" role="tablist" aria-label="选择榜单平台">
      <button
        v-for="p in platforms"
        :key="p.id"
        type="button"
        role="tab"
        :aria-selected="activePlatform === p.id"
        :class="['ranking-platform-tab', { active: activePlatform === p.id }]"
        @click="selectPlatform(p.id)"
      >
        {{ p.name }}
      </button>
    </div>

    <div class="ranking-subbar">
      <div class="ranking-board-pills" role="tablist" aria-label="选择子榜单">
        <button
          v-for="b in currentPlatformMeta?.boards || []"
          :key="b.id"
          type="button"
          role="tab"
          :aria-selected="activeBoard === b.id"
          :class="['ranking-board-pill', { active: activeBoard === b.id }]"
          @click="selectBoard(b.id)"
        >
          {{ b.name }}
        </button>
      </div>

      <div class="ranking-tools-right">
        <div class="ranking-filter-box">
          <Search :size="14" class="ranking-filter-icon" />
          <input
            v-model="filterText"
            type="text"
            placeholder="榜内筛选…"
            aria-label="在当前榜单中筛选"
          />
          <button
            v-if="filterText"
            type="button"
            class="ranking-filter-clear"
            aria-label="清空筛选"
            @click="filterText = ''"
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
          <span>{{ refreshing ? '刷新中' : (updatedLabel || '刷新') }}</span>
        </button>
      </div>
    </div>
  </section>

  <div v-if="error" class="error ranking-error" role="alert">
    <AlertCircle :size="16" />
    <span>{{ error }}</span>
    <button type="button" class="text-button" @click="fetchBoard(true)">重试</button>
  </div>

  <div v-if="loading && !data" class="ranking-loading" role="status">
    <LoaderCircle :size="28" class="spin" />
    <p class="muted">正在拉取最新榜单…</p>
  </div>

  <div v-else-if="!filteredItems.length" class="empty ranking-empty">
    <Sparkles :size="36" />
    <p class="muted">{{ filterText ? '当前筛选条件下没有匹配书籍。' : '暂无榜单数据，请点击刷新重试。' }}</p>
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
          <span v-if="item.metric" class="ranking-metric">{{ item.metric }}</span>
          <span v-else class="ranking-metric muted">热门上榜</span>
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
  transition: all 0.16s ease;
}

.ranking-platform-tab:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.ranking-platform-tab.active {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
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
  transition: all 0.15s ease;
}

.ranking-board-pill:hover {
  color: var(--ink);
  background: color-mix(in srgb, var(--ink) 9%, transparent);
}

.ranking-board-pill.active {
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 12%, transparent);
  border-color: color-mix(in srgb, var(--accent) 32%, transparent);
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
  overflow: hidden;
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
  background: rgba(24, 24, 27, 0.78);
  color: #fff;
  font-size: 11px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  backdrop-filter: blur(4px);
}

.ranking-rank-badge.top-1 {
  background: linear-gradient(135deg, #d97706, #f59e0b);
}

.ranking-rank-badge.top-2 {
  background: linear-gradient(135deg, #64748b, #94a3b8);
}

.ranking-rank-badge.top-3 {
  background: linear-gradient(135deg, #b45309, #d97706);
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
  flex-shrink: 0;
  white-space: nowrap;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--accent) 12%, transparent);
  color: var(--accent);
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
  opacity: 0.78;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ranking-cat-pill {
  flex-shrink: 0;
  font-size: 10.5px;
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
  background: var(--accent);
  color: #fff;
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
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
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
</style>
