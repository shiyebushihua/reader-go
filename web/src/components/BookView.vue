<script setup lang="ts">
import { ref, onMounted, computed, nextTick } from 'vue'
import {
  ArrowLeft,
  BookOpen,
  RefreshCw,
  Trash2,
  Search,
  ArrowRight,
  Download,
  X,
  Shuffle,
  ArrowUpDown,
  LocateFixed,
  LoaderCircle,
  ChevronDown,
  ChevronUp,
  SlidersHorizontal
} from 'lucide-vue-next'
import { api, id, message, getExportUrl, streamSearch } from '../api'
import type { Book, Chapter, Source, SearchResult } from '../types'
import { showConfirm } from '../confirm'
import {
  saveBook,
  getBook,
  saveChapters,
  getChapters,
  getCachedChapterIds,
  batchCacheChapters,
  removeBookCache
} from '../offline'
import BookCover from './BookCover.vue'

const props = defineProps<{ bookId: string }>()
const book = ref<Book | null>(null)
const chapters = ref<Chapter[]>([])
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const query = ref('')
const group = ref('')
const isOfflineReady = ref(false)
const introExpanded = ref(false)
const toolsExpanded = ref(false)

const cachedChapterIds = ref<Set<string>>(new Set())
const cachedCount = computed(() => cachedChapterIds.value.size)
const cachingBusy = ref(false)
const cachingProgress = ref({
  current: 0,
  total: 0,
  chapterTitle: '',
  percent: 0
})
let abortController: AbortController | null = null

const path = `/books/${id(props.bookId)}`
const tocReversed = ref(false)
const filtered = computed(() => {
  const list = chapters.value.filter(c => c.title.includes(query.value))
  return tocReversed.value ? [...list].reverse() : list
})

// 换源中心状态
const sourcesMap = ref<Record<string, string>>({})
const changeSourceOpen = ref(false)
const changeSourceLoading = ref(false)
const changeSourceResults = ref<SearchResult[]>([])
const changeSourceError = ref('')
const changeSourceSubmitting = ref(false)
const changeSourceQuery = ref('')
const changeSourceProgress = ref({ completed: 0, total: 0 })
let changeSourceAbort: AbortController | null = null

const currentSourceName = computed(() => {
  if (book.value?.sourceName) return book.value.sourceName
  if (!book.value?.sourceId) return ''
  return sourcesMap.value[book.value.sourceId] || ''
})

function isCurrentSourceItem(item: SearchResult): boolean {
  if (!book.value) return false
  return item.sourceId === book.value.sourceId && (!book.value.url || item.url === book.value.url)
}

function closeChangeSourceModal() {
  if (changeSourceAbort) {
    changeSourceAbort.abort()
    changeSourceAbort = null
  }
  changeSourceLoading.value = false
  changeSourceOpen.value = false
}

async function loadSourcesMap() {
  try {
    const list = await api<Source[]>('/sources?brief=1')
    const map: Record<string, string> = {}
    for (const s of list || []) {
      map[s.id] = s.name
    }
    sourcesMap.value = map
  } catch {
    // non-fatal metadata lookup
  }
}

async function openChangeSourceModal() {
  if (!book.value || book.value.kind !== 'online') return
  changeSourceOpen.value = true
  changeSourceQuery.value = book.value.title
  await executeSearchSources()
}

function rankChangeSource(list: SearchResult[]): SearchResult[] {
  const targetTitle = (book.value?.title || '').trim().toLowerCase()
  const targetAuthor = (book.value?.author || '').trim().toLowerCase()
  const score = (r: SearchResult) => {
    let s = 0
    const t = (r.title || '').trim().toLowerCase()
    const a = (r.author || '').trim().toLowerCase()
    if (isCurrentSourceItem(r)) s += 500
    if (t === targetTitle) s += 100
    else if (targetTitle && t.includes(targetTitle)) s += 50
    if (targetAuthor && a && (a === targetAuthor || a.includes(targetAuthor) || targetAuthor.includes(a))) s += 40
    if (r.latestChapter) s += 10
    return s
  }
  return [...list].sort((a, b) => score(b) - score(a))
}

async function executeSearchSources() {
  const kw = changeSourceQuery.value.trim()
  if (!kw) return
  if (changeSourceAbort) {
    changeSourceAbort.abort()
    changeSourceAbort = null
  }
  changeSourceLoading.value = true
  changeSourceError.value = ''
  changeSourceResults.value = []
  changeSourceProgress.value = { completed: 0, total: 0 }
  const abort = new AbortController()
  changeSourceAbort = abort
  let failedSources = 0
  let timeoutSources = 0
  try {
    const seen = new Set<string>()
    await streamSearch(
      { keyword: kw, timeoutSeconds: 15 },
      {
        onStart: (data) => {
          changeSourceProgress.value = { completed: 0, total: data.total }
          if (data.total === 0) {
            changeSourceError.value = '当前没有已启用的书源，请先前往「书源管理」导入并启用书源。'
          }
        },
        onProgress: (p) => {
          changeSourceProgress.value = { completed: p.completed, total: p.total }
          if (p.sourceId && p.sourceName && !sourcesMap.value[p.sourceId]) {
            sourcesMap.value[p.sourceId] = p.sourceName
          }
          if (p.status === 'timeout') timeoutSources++
          else if (p.status === 'error') failedSources++
          if (p.results && p.results.length > 0) {
            const merged = [...changeSourceResults.value]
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
              changeSourceResults.value = rankChangeSource(merged)
            }
          }
        },
        onDone: () => {
          if (!changeSourceResults.value.length && changeSourceProgress.value.total > 0) {
            changeSourceError.value = `已检索 ${changeSourceProgress.value.total} 个书源，未找到匹配书源（超时 ${timeoutSources} 个、失败 ${failedSources} 个）。可尝试精简关键词重试。`
          }
        }
      },
      abort.signal
    )
  } catch (e) {
    if (!abort.signal.aborted) {
      changeSourceError.value = `换源检索失败：${message(e)}`
    }
  } finally {
    if (changeSourceAbort === abort) {
      changeSourceAbort = null
      changeSourceLoading.value = false
    }
  }
}

async function applyChangeSource(item: SearchResult) {
  if (!book.value || changeSourceSubmitting.value || isCurrentSourceItem(item)) return
  changeSourceSubmitting.value = true
  changeSourceError.value = ''
  try {
    await api(`${path}/change-source`, 'POST', {
      sourceId: item.sourceId,
      url: item.url
    })
    closeChangeSourceModal()
    await load()
    notice.value = `已切换至书源「${item.sourceName || sourcesMap.value[item.sourceId] || '新书源'}」，共 ${chapters.value.length} 章。`
  } catch (e) {
    changeSourceError.value = `切换书源失败：${message(e)}`
  } finally {
    changeSourceSubmitting.value = false
  }
}

async function scrollToCurrentChapter() {
  if (!book.value?.progress?.chapterId) return
  query.value = ''
  await nextTick()
  const el = document.querySelector('.chapter-grid > a.selected') as HTMLElement | null
  el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}

async function refreshCachedStatus() {
  if (props.bookId) {
    cachedChapterIds.value = await getCachedChapterIds(props.bookId)
  }
}

async function load() {
  error.value = ''
  // Instant hydration from IndexedDB so opening book detail has 0ms perceived wait
  const [cachedBook, cachedChapters] = await Promise.all([
    getBook(props.bookId),
    getChapters(props.bookId)
  ])
  if (cachedBook) {
    book.value = cachedBook
    chapters.value = cachedChapters || []
    group.value = cachedBook.group || ''
    loading.value = false
    void refreshCachedStatus()
  } else {
    loading.value = true
  }
  try {
    const [b, c] = await Promise.all([
      api<Book>(path),
      api<Chapter[]>(`${path}/chapters`)
    ])
    book.value = b
    chapters.value = c || []
    group.value = b.group || ''
    isOfflineReady.value = false
    saveBook(b).catch(() => {})
    saveChapters(b.id, chapters.value).catch(() => {})
  } catch (e) {
    if (cachedBook) {
      isOfflineReady.value = true
      notice.value = '已离线'
      error.value = ''
    } else {
      error.value = message(e)
    }
  } finally {
    loading.value = false
    await refreshCachedStatus()
  }
}

async function saveGroup() {
  busy.value = true
  error.value = ''
  try {
    await api(path, 'PATCH', { group: group.value.trim() })
    if (book.value) book.value.group = group.value.trim()
    notice.value = '分组已保存。'
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}

async function refresh() {
  busy.value = true
  error.value = ''
  try {
    await api(`${path}/refresh`, 'POST')
    await load()
    notice.value = '目录已更新。'
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}

async function remove() {
  const ok = await showConfirm({
    title: '移除书籍',
    message: '确定从书架移除吗？',
    confirmText: '确认移除',
    cancelText: '取消',
    danger: true
  })
  if (!ok) return
  busy.value = true
  try {
    await api(path, 'DELETE')
    await removeBookCache(props.bookId)
    location.hash = '/library'
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}

async function startBatchCaching(startIndex: number) {
  if (cachingBusy.value || !book.value) return
  cachingBusy.value = true
  notice.value = ''
  abortController = new AbortController()
  const totalToCache = Math.max(0, chapters.value.length - startIndex)
  cachingProgress.value = {
    current: 0,
    total: totalToCache,
    chapterTitle: '',
    percent: 0
  }
  try {
    const res = await batchCacheChapters({
      bookId: book.value.id,
      chapters: chapters.value,
      startIndex,
      signal: abortController.signal,
      onProgress: (p) => {
        cachingProgress.value = {
          current: p.current,
          total: p.total,
          chapterTitle: p.chapterTitle,
          percent: p.percent
        }
      }
    })
    if (res.cancelled) {
      notice.value = '离线缓存已停止。'
    } else {
      notice.value = `离线缓存已完成（已缓存 ${res.cached} 章新内容）。`
    }
  } catch {
    notice.value = '离线缓存过程中出现异常，部分章节已保存。'
  } finally {
    cachingBusy.value = false
    abortController = null
    await refreshCachedStatus()
  }
}

function cacheSubsequent() {
  const currentChapterId = book.value?.progress?.chapterId
  let startIndex = 0
  if (currentChapterId) {
    const idx = chapters.value.findIndex(c => c.id === currentChapterId)
    if (idx >= 0) startIndex = idx
  }
  startBatchCaching(startIndex)
}

function cacheAll() {
  startBatchCaching(0)
}

function cancelCaching() {
  if (abortController) {
    abortController.abort()
    abortController = null
  }
}

onMounted(() => {
  load()
  loadSourcesMap()
})
</script>

<template>
  <div class="page-top-nav">
    <a href="#/library" class="back-link"><ArrowLeft :size="16" />返回书架</a>
  </div>
  <div v-if="error" class="error" role="alert">
    <span>{{ error }}</span>
    <div class="actions">
      <button v-if="book?.kind === 'online'" class="text-button" @click="openChangeSourceModal">
        <Shuffle :size="15" /> 一键换源
      </button>
      <button class="text-button" @click="load">重新加载</button>
    </div>
  </div>
  <div v-if="notice" class="success" role="status">{{ notice }}</div>
  <div v-if="loading" class="empty" role="status">加载中…</div>
  <template v-else-if="book">
    <section class="book-detail">
      <BookCover :title="book.title" :kind="book.kind" />
      <div class="book-detail-info">
        <div class="detail-header-tags">
          <span class="eyebrow">{{ book.kind === 'online' ? '网络' : '本地' }}</span>
          <span v-if="currentSourceName" class="source-origin-badge">{{ currentSourceName }}</span>
          <span v-if="isOfflineReady" class="offline-badge">离线缓存就绪</span>
        </div>
        <h1>{{ book.title }}</h1>
        <p class="muted book-meta-row">
          <span>{{ book.author || '佚名' }}</span>
          <span class="dot">·</span>
          <span>共 {{ book.chapterCount }} 章</span>
          <span class="dot">·</span>
          <span>{{ book.kind.toUpperCase() }}</span>
          <span v-if="book.progress" class="detail-progress-chip">已读至 {{ Math.round(book.progress.position * 100) }}%</span>
        </p>
        <div class="book-intro-wrap">
          <p :class="['book-intro', { clamped: !introExpanded }]">{{ book.intro || '暂无简介。' }}</p>
          <button
            v-if="(book.intro || '').length > 80"
            type="button"
            class="intro-toggle-btn"
            @click="introExpanded = !introExpanded"
          >
            <component :is="introExpanded ? ChevronUp : ChevronDown" :size="14" />
            <span>{{ introExpanded ? '收起简介' : '展开简介' }}</span>
          </button>
        </div>
        <div class="actions detail-actions-primary">
          <a v-if="chapters.length" class="button primary" :href="`#/read/${id(book.id)}`">
            <BookOpen :size="18" />{{ book.progress ? '继续阅读' : '开始阅读' }}<ArrowRight :size="17" />
          </a>
          <button v-else disabled>暂无可读章节</button>
          <button v-if="book.kind === 'online'" :disabled="busy || cachingBusy" @click="openChangeSourceModal" title="换源">
            <Shuffle :size="16" />换源
          </button>
          <button v-if="book.kind === 'online'" :disabled="busy || cachingBusy" @click="refresh" title="更新目录">
            <RefreshCw :size="16" />更新目录
          </button>
          <button v-if="chapters.length && !cachingBusy" :disabled="busy" @click="cacheSubsequent" title="离线缓存后续章节">
            <Download :size="16" />缓存后续
          </button>
          <button v-if="chapters.length && !cachingBusy" :disabled="busy" @click="cacheAll" title="缓存全书">
            <Download :size="16" />离线全书
          </button>
          <button
            type="button"
            class="button secondary"
            @click="toolsExpanded = !toolsExpanded"
            :title="toolsExpanded ? '收起' : '更多'"
          >
            <SlidersHorizontal :size="15" />
            <span>{{ toolsExpanded ? '收起' : '更多' }}</span>
          </button>
          <button v-if="cachingBusy" class="danger" @click="cancelCaching">
            <X :size="16" />取消缓存
          </button>
        </div>
        <div v-if="chapters.length" class="offline-cache-panel">
          <div class="offline-cache-status">
            <span class="offline-cached-count">已缓存 {{ cachedCount }} / {{ chapters.length }} 章</span>
            <span v-if="cachingBusy" class="offline-progress-text">
              缓存中：{{ cachingProgress.chapterTitle || '…' }} ({{ cachingProgress.current }}/{{ cachingProgress.total }})
            </span>
          </div>
          <div v-if="cachingBusy" class="offline-progress-track">
            <div class="offline-progress-bar" :style="{ width: `${cachingProgress.percent}%` }"></div>
          </div>
        </div>
        <p v-if="book.progress" class="fine-print">
          读至：{{ chapters.find(c => c.id === book?.progress?.chapterId)?.title || '当前章节' }} ({{ Math.round(book.progress.position * 100) }}%)
        </p>
        <div v-if="toolsExpanded" class="book-secondary-tools">
          <form class="inline-form" @submit.prevent="saveGroup">
            <label>分组<input v-model="group" maxlength="80" placeholder="分组名称" /></label>
            <button :disabled="busy">保存</button>
          </form>
          <a v-if="chapters.length" class="button secondary" :href="getExportUrl(book.id)" target="_blank" title="导出TXT">
            <Download :size="15" />导出TXT
          </a>
          <button class="text-button danger" :disabled="busy" @click="remove">
            <Trash2 :size="15" />移除
          </button>
        </div>
      </div>
    </section>
    <section class="toc-section">
      <div class="section-heading toc-heading-bar">
        <h2>目录 <span class="count">{{ chapters.length }}</span></h2>
        <div class="toc-controls-row">
          <button
            v-if="book.progress?.chapterId && chapters.length"
            type="button"
            class="secondary compact-btn"
            @click="scrollToCurrentChapter"
            title="定位当前章"
          >
            <LocateFixed :size="15" />
            <span>定位</span>
          </button>
          <button
            v-if="chapters.length > 1"
            type="button"
            class="secondary compact-btn"
            @click="tocReversed = !tocReversed"
            :title="tocReversed ? '正序' : '倒序'"
          >
            <ArrowUpDown :size="15" />
            <span>{{ tocReversed ? "倒序" : "正序" }}</span>
          </button>
          <label class="search-input">
            <Search :size="16" />
            <input v-model="query" aria-label="搜索章节" placeholder="搜索章节" />
          </label>
        </div>
      </div>
      <div class="chapter-grid">
        <a
          v-for="chapter in filtered"
          :key="chapter.id"
          :href="`#/read/${id(book.id)}/${id(chapter.id)}`"
          :class="{ selected: book.progress?.chapterId === chapter.id }"
        >
          <span>{{ String(chapter.index + 1).padStart(2, '0') }}</span>
          <em class="chapter-link-title">{{ chapter.title }}</em>
          <small v-if="cachedChapterIds.has(chapter.id)" class="chapter-cached-dot" title="已离线缓存">已缓存</small>
          <BookOpen v-if="book.progress?.chapterId === chapter.id" :size="15" />
        </a>
      </div>
      <p v-if="!filtered.length" class="empty">
        {{ chapters.length ? '没有匹配的章节。' : '暂无章节。' }}
      </p>
    </section>

    <!-- 详情页换源中心弹窗 -->
    <div v-if="changeSourceOpen" class="modal-backdrop" @click="closeChangeSourceModal">
      <div class="modal-card change-source-dialog" @click.stop>
        <div class="modal-header">
          <div>
            <h3>换源</h3>
            <p class="muted" style="font-size: 13px; margin-top: 2px;">
              《{{ book.title }}》
              <span class="current-source-pill">当前书源：{{ currentSourceName || '未知书源' }}</span>
            </p>
          </div>
          <button class="icon-button" @click="closeChangeSourceModal" aria-label="关闭换源">
            <X :size="18" />
          </button>
        </div>

        <div class="modal-search-row">
          <input
            v-model="changeSourceQuery"
            placeholder="搜索关键词…"
            @keyup.enter="executeSearchSources"
          />
          <button class="primary" :disabled="changeSourceLoading" @click="executeSearchSources">
            <LoaderCircle v-if="changeSourceLoading" class="spin" :size="15" />
            <Search v-else :size="15" />
            <span>{{ changeSourceLoading ? '检索中' : '搜索' }}</span>
          </button>
        </div>

        <div v-if="changeSourceLoading && changeSourceProgress.total > 0" class="change-source-progress muted">
          <LoaderCircle class="spin" :size="14" />
          <span>正在实时检索书源 {{ changeSourceProgress.completed }} / {{ changeSourceProgress.total }}（已发现 {{ changeSourceResults.length }} 个匹配）</span>
        </div>

        <div v-if="changeSourceError" class="error message-box" style="margin: 12px 20px 0;">
          <span>{{ changeSourceError }}</span>
          <a href="#/sources" class="text-button">前往书源管理</a>
        </div>

        <div class="change-source-body">
          <div v-if="changeSourceLoading && !changeSourceResults.length" class="empty" style="padding: 40px 0;">
            <LoaderCircle class="spin" :size="28" />
            <p class="muted" style="margin-top: 10px;">正在检索可用书源…</p>
          </div>

          <div v-else-if="!changeSourceResults.length" class="empty" style="padding: 40px 0;">
            <p class="muted">未找到其他书源，可修改关键词后重新搜索。</p>
          </div>

          <div v-else class="source-candidates-list">
            <div
              v-for="(item, idx) in changeSourceResults"
              :key="`${item.sourceId}:${item.url}:${idx}`"
              :class="['source-card-item', { active: isCurrentSourceItem(item) }]"
              @click="applyChangeSource(item)"
            >
              <div class="source-badge-tag">
                {{ item.sourceName || sourcesMap[item.sourceId] || '书源 ' + item.sourceId.substring(0, 8) }}
              </div>
              <div class="source-info-main">
                <div class="source-title-row">
                  <strong>{{ item.title }}</strong>
                  <span v-if="item.author" class="source-author">作者：{{ item.author }}</span>
                  <span v-if="isCurrentSourceItem(item)" class="current-badge">当前在用</span>
                </div>
                <p v-if="item.latestChapter" class="source-latest-chapter" style="font-size: 12px; color: var(--accent); margin: 2px 0 0;">
                  最新：{{ item.latestChapter }}
                </p>
                <p class="source-url-text muted">{{ item.url }}</p>
                <p v-if="item.intro" class="source-intro-text">{{ item.intro }}</p>
              </div>
              <button
                class="source-action-btn"
                :disabled="changeSourceSubmitting || isCurrentSourceItem(item)"
                @click.stop="applyChangeSource(item)"
              >
                <LoaderCircle v-if="changeSourceSubmitting" class="spin" :size="14" />
                <span v-else>{{ isCurrentSourceItem(item) ? '使用中' : '切换此源' }}</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
