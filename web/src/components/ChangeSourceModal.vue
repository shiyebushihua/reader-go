<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import { Search, X, LoaderCircle, Square, Sparkles, Clock, Check, Filter } from 'lucide-vue-next'
import { api, id, message, streamSearch } from '../api'
import type { Book, Source, SearchResult } from '../types'

const props = defineProps<{
  open: boolean
  book: Book | null
  currentChapterTitle?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'changed', payload: { sourceName: string; currentChapterId?: string }): void
}>()

const sourcesMap = ref<Record<string, string>>({})
const query = ref('')
const loading = ref(false)
const submittingKey = ref('')
const results = ref<SearchResult[]>([])
const error = ref('')
const progress = ref({ completed: 0, total: 0 })
const exactOnly = ref(false)
let abortCtrl: AbortController | null = null

const currentSourceName = computed(() => {
  if (props.book?.sourceName) return props.book.sourceName
  if (!props.book?.sourceId) return ''
  return sourcesMap.value[props.book.sourceId] || ''
})

const progressPercent = computed(() => {
  if (!progress.value.total) return 0
  return Math.min(100, Math.round((progress.value.completed / progress.value.total) * 100))
})

function normalizeText(s: string): string {
  return (s || '').toLowerCase().trim().replace(/[《》「」『』（）()【】\[\]：:·\s\t]+/g, '')
}

function isCurrentSourceItem(item: SearchResult): boolean {
  if (!props.book) return false
  return item.sourceId === props.book.sourceId && (!props.book.url || item.url === props.book.url)
}

function isExactMatch(item: SearchResult): boolean {
  const targetTitle = normalizeText(props.book?.title || '')
  const t = normalizeText(item.title)
  return !!targetTitle && t === targetTitle
}

function rankResults(list: SearchResult[]): SearchResult[] {
  const targetTitle = normalizeText(props.book?.title || '')
  const targetAuthor = normalizeText(props.book?.author || '')
  const score = (r: SearchResult) => {
    let s = 0
    const t = normalizeText(r.title)
    const a = normalizeText(r.author)
    if (isCurrentSourceItem(r)) s += 500
    if (targetTitle && t === targetTitle) s += 100
    else if (targetTitle && t.includes(targetTitle)) s += 50
    if (targetAuthor && a && (a === targetAuthor || a.includes(targetAuthor) || targetAuthor.includes(a))) s += 40
    if (r.latestChapter) s += 10
    return s
  }
  return [...list].sort((a, b) => score(b) - score(a))
}

const exactCount = computed(() => results.value.filter(r => isCurrentSourceItem(r) || isExactMatch(r)).length)

const displayResults = computed(() => {
  if (!exactOnly.value) return results.value
  return results.value.filter(r => isCurrentSourceItem(r) || isExactMatch(r))
})

async function loadSourcesMap() {
  if (Object.keys(sourcesMap.value).length) return
  try {
    const list = await api<Source[]>('/sources?brief=1')
    const map: Record<string, string> = {}
    for (const s of list || []) map[s.id] = s.name
    sourcesMap.value = map
  } catch {
    // non-fatal
  }
}

function stopSearch() {
  if (abortCtrl) {
    abortCtrl.abort()
    abortCtrl = null
  }
  loading.value = false
}

function handleClose() {
  stopSearch()
  emit('close')
}

async function executeSearch() {
  const kw = query.value.trim()
  if (!kw) return
  stopSearch()
  loading.value = true
  error.value = ''
  results.value = []
  progress.value = { completed: 0, total: 0 }
  const abort = new AbortController()
  abortCtrl = abort
  let failedSources = 0
  let timeoutSources = 0
  try {
    const seen = new Set<string>()
    await streamSearch(
      { keyword: kw, timeoutSeconds: 15 },
      {
        onStart: (data) => {
          progress.value = { completed: 0, total: data.total }
          if (data.total === 0) {
            error.value = '当前没有已启用的书源，请先前往「书源管理」导入并启用书源。'
          }
        },
        onProgress: (p) => {
          progress.value = { completed: p.completed, total: p.total }
          if (p.sourceId && p.sourceName && !sourcesMap.value[p.sourceId]) {
            sourcesMap.value[p.sourceId] = p.sourceName
          }
          if (p.status === 'timeout') timeoutSources++
          else if (p.status === 'error') failedSources++
          if (p.results && p.results.length > 0) {
            const merged = [...results.value]
            let added = false
            for (const item of p.results) {
              const k = `${item.sourceId}:${item.url}`
              if (!seen.has(k)) {
                seen.add(k)
                merged.push(item)
                added = true
              }
            }
            if (added) {
              results.value = rankResults(merged)
            }
          }
        },
        onDone: () => {
          if (!results.value.length && progress.value.total > 0) {
            error.value = `已检索 ${progress.value.total} 个书源，未找到匹配书源（超时 ${timeoutSources} 个、失败 ${failedSources} 个）。可尝试精简关键词重试。`
          }
        }
      },
      abort.signal
    )
  } catch (e) {
    if (!abort.signal.aborted) {
      error.value = `换源检索失败：${message(e)}`
    }
  } finally {
    if (abortCtrl === abort) {
      abortCtrl = null
      loading.value = false
    }
  }
}

async function applySource(item: SearchResult) {
  if (!props.book || submittingKey.value || isCurrentSourceItem(item)) return
  const k = `${item.sourceId}:${item.url}`
  submittingKey.value = k
  error.value = ''
  try {
    const payload: Record<string, string> = {
      sourceId: item.sourceId,
      url: item.url
    }
    if (props.currentChapterTitle) {
      payload.currentChapterTitle = props.currentChapterTitle
    }
    const res = await api<{ ok?: boolean; currentChapterId?: string; sourceName?: string }>(
      `/books/${id(props.book.id)}/change-source`,
      'POST',
      payload
    )
    stopSearch()
    emit('changed', {
      sourceName: res?.sourceName || item.sourceName || sourcesMap.value[item.sourceId] || '新书源',
      currentChapterId: res?.currentChapterId
    })
  } catch (e) {
    error.value = `切换书源失败：${message(e)}`
  } finally {
    submittingKey.value = ''
  }
}

watch(
  () => props.open,
  async (isOpen) => {
    if (isOpen && props.book) {
      error.value = ''
      exactOnly.value = false
      query.value = props.book.title || ''
      void loadSourcesMap()
      await executeSearch()
    } else if (!isOpen) {
      stopSearch()
    }
  }
)

onUnmounted(() => {
  stopSearch()
})
</script>

<template>
  <div v-if="open" class="modal-backdrop" @click="handleClose">
    <div class="modal-card change-source-dialog cs-dialog-enhanced" @click.stop>
      <div class="modal-header">
        <div class="cs-header-info">
          <h3>换源</h3>
          <p class="muted cs-header-sub">
            《{{ book?.title }}》
            <span class="current-source-pill">当前：{{ currentSourceName || '未知书源' }}</span>
          </p>
        </div>
        <button type="button" class="icon-button" @click="handleClose" aria-label="关闭换源">
          <X :size="18" />
        </button>
      </div>

      <div class="modal-search-row">
        <input
          v-model="query"
          placeholder="搜索书名关键词…"
          @keyup.enter="executeSearch"
        />
        <button v-if="loading" type="button" class="cs-stop-btn" @click="stopSearch">
          <Square :size="14" />
          <span>停止</span>
        </button>
        <button v-else type="button" class="primary" @click="executeSearch">
          <Search :size="15" />
          <span>搜索</span>
        </button>
      </div>

      <!-- 进度条与精准过滤栏 -->
      <div v-if="progress.total > 0 || results.length > 0" class="cs-status-bar">
        <div class="cs-status-top">
          <span class="cs-status-text muted">
            <LoaderCircle v-if="loading" class="spin" :size="13" />
            <Check v-else :size="13" style="color: var(--accent);" />
            <template v-if="loading">
              检索中 {{ progress.completed }} / {{ progress.total }} 源 · 已发现 {{ results.length }} 个
            </template>
            <template v-else>
              完成 {{ progress.completed }} / {{ progress.total }} 源 · 共 {{ results.length }} 个候选
            </template>
          </span>

          <button
            v-if="results.length > 0"
            type="button"
            :class="['cs-filter-chip', { active: exactOnly }]"
            @click="exactOnly = !exactOnly"
          >
            <Filter :size="12" />
            <span>仅同名 ({{ exactCount }})</span>
          </button>
        </div>
        <div v-if="progress.total > 0" class="cs-progress-track">
          <div class="cs-progress-fill" :style="{ width: `${progressPercent}%` }"></div>
        </div>
      </div>

      <div v-if="error" class="error message-box cs-error-box">
        <span>{{ error }}</span>
        <a href="#/sources" class="text-button" @click="handleClose">书源管理</a>
      </div>

      <div class="change-source-body">
        <div v-if="loading && !results.length" class="empty cs-empty">
          <LoaderCircle class="spin" :size="26" />
          <p class="muted">正在实时检索可用书源…</p>
        </div>

        <div v-else-if="!displayResults.length" class="empty cs-empty">
          <p class="muted">
            {{ exactOnly && results.length ? '暂无完全同名结果，可关闭「仅同名」查看全部候选。' : '未找到其他书源，可精简关键词后重新搜索。' }}
          </p>
        </div>

        <div v-else class="cs-list">
          <div
            v-for="(item, idx) in displayResults"
            :key="`${item.sourceId}:${item.url}:${idx}`"
            :class="['cs-item', { active: isCurrentSourceItem(item) }]"
            :title="item.url"
            @click="applySource(item)"
          >
            <div class="cs-item-main">
              <div class="cs-item-badges">
                <span class="cs-source-name">
                  {{ item.sourceName || sourcesMap[item.sourceId] || '书源 ' + item.sourceId.substring(0, 8) }}
                </span>
                <span v-if="isCurrentSourceItem(item)" class="cs-pill current">当前在用</span>
                <span v-else-if="isExactMatch(item)" class="cs-pill exact">
                  <Sparkles :size="11" /> 同名匹配
                </span>
              </div>

              <div class="cs-item-title-row">
                <strong>{{ item.title }}</strong>
                <span v-if="item.author" class="cs-author">{{ item.author }}</span>
              </div>

              <p v-if="item.latestChapter" class="cs-latest">
                <Clock :size="12" />
                <span>{{ item.latestChapter }}</span>
              </p>
            </div>

            <button
              type="button"
              :class="['cs-switch-btn', { current: isCurrentSourceItem(item) }]"
              :disabled="!!submittingKey || isCurrentSourceItem(item)"
              @click.stop="applySource(item)"
            >
              <LoaderCircle v-if="submittingKey === `${item.sourceId}:${item.url}`" class="spin" :size="14" />
              <span v-else>{{ isCurrentSourceItem(item) ? '使用中' : '切换' }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cs-dialog-enhanced {
  max-width: 600px;
  width: min(94vw, 600px);
}

.cs-header-info {
  min-width: 0;
}

.cs-header-sub {
  font-size: 13px;
  margin: 3px 0 0;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.cs-stop-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 14px;
  border-radius: 10px;
  border: 1px solid rgba(220, 38, 38, 0.35);
  background: rgba(220, 38, 38, 0.08);
  color: #dc2626;
  font-size: 13.5px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.cs-stop-btn:hover {
  background: rgba(220, 38, 38, 0.14);
}

.cs-status-bar {
  padding: 8px 20px 10px;
  border-bottom: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.cs-status-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.cs-status-text {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}

.cs-filter-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 10px;
  border-radius: 999px;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--muted);
  font-size: 12px;
  cursor: pointer;
  transition: all 0.15s ease;
}

.cs-filter-chip.active {
  background: color-mix(in srgb, var(--accent) 12%, transparent);
  border-color: var(--accent);
  color: var(--accent);
  font-weight: 600;
}

.cs-progress-track {
  height: 3px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--ink) 8%, transparent);
  overflow: hidden;
}

.cs-progress-fill {
  height: 100%;
  background: var(--accent);
  border-radius: 999px;
  transition: width 0.2s ease;
}

.cs-error-box {
  margin: 12px 20px 0;
}

.cs-empty {
  padding: 40px 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.cs-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.cs-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--paper);
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.cs-item:hover {
  border-color: var(--accent);
}

.cs-item.active {
  border-color: var(--accent);
  background: color-mix(in srgb, var(--accent) 6%, var(--paper));
}

.cs-item-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.cs-item-badges {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.cs-source-name {
  font-size: 12px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--ink) 7%, transparent);
  color: var(--ink);
}

.cs-pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
}

.cs-pill.current {
  background: var(--accent);
  color: #fff;
}

.cs-pill.exact {
  background: color-mix(in srgb, var(--accent) 12%, transparent);
  color: var(--accent);
}

.cs-item-title-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 14.5px;
  color: var(--ink);
}

.cs-author {
  font-size: 12.5px;
  color: var(--muted);
}

.cs-latest {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--accent);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cs-switch-btn {
  flex-shrink: 0;
  padding: 6px 14px;
  border-radius: 8px;
  border: 1px solid var(--accent);
  background: var(--accent);
  color: #fff;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.cs-switch-btn.current,
.cs-switch-btn:disabled {
  opacity: 0.6;
  cursor: default;
}

.cs-switch-btn.current {
  background: transparent;
  color: var(--accent);
}
</style>
