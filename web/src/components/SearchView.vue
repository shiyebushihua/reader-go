<script setup lang="ts">
import { ref, nextTick, onMounted, onUnmounted, onActivated, onDeactivated, computed, watch } from 'vue'
import {
  Search,
  ArrowRight,
  Plus,
  Check,
  LoaderCircle,
  Globe2,
  Square,
  ChevronDown,
  ChevronUp,
  ChevronLeft,
  ChevronRight,
  AlertCircle,
  Sparkles,
  Zap,
  Radio,
  SlidersHorizontal,
  X,
  CheckSquare,
  Clock,
  BookOpen,
  Layers,
  ListFilter
} from 'lucide-vue-next'
import { api, id, message, streamSearch, type StreamSearchProgress, type StreamSearchStart } from '../api'
import type { Source, SearchResult, Book, AggregatedWork } from '../types'
import BookCover from './BookCover.vue'
import { books as shelf, load as loadShelf, loaded, session, updateShelf } from '../stores/library'

interface SourceStatus {
  id: string
  name: string
  status: 'pending' | 'searching' | 'success' | 'error' | 'timeout'
  count: number
  error?: string
}

const sources = ref<Source[]>([])
const selected = ref<string[]>([])
const keyword = ref('')
const searchInput = ref<HTMLInputElement | null>(null)
function clearKeyword() {
  keyword.value = ''
  searchInput.value?.focus()
}
const results = ref<SearchResult[]>([])
const loading = ref(true)
const searching = ref(false)
const searched = ref(false)
const stopped = ref(false)
const error = ref('')
const adding = ref('')
const readingKey = ref('')
const added = ref<Record<string, string>>({})
const searchedKeyword = ref('')
const sourceFilter = ref<'hasBooks' | 'searching' | 'failed' | 'all'>('hasBooks')
const requestError = ref('')
const fallbackUsed = ref(false)
const shelfUnavailable = ref(false)
const failed = computed(() => Object.values(sourceStatuses.value).filter(s => s.status === 'timeout' || s.status === 'error'))
const sourceNames = computed(() => new Map(sources.value.map(s => [s.id, s.name])))
function sourceLabel(item: SearchResult) {
  return sourceNames.value.get(item.sourceId) || item.sourceName || item.sourceId || '在线书源'
}
const pendingAutoSearch = ref(false)

defineOptions({ name: 'SearchView' })

// 本地搜索历史（最近 10 条）
const HISTORY_KEY = 'reader_search_history'
function loadHistory(): string[] {
  try {
    const raw = localStorage.getItem(HISTORY_KEY)
    const arr = raw ? JSON.parse(raw) : []
    return Array.isArray(arr) ? arr.filter((x): x is string => typeof x === 'string' && !!x.trim()).slice(0, 10) : []
  } catch {
    return []
  }
}
const searchHistory = ref<string[]>(loadHistory())
function pushHistory(kw: string) {
  const clean = kw.trim()
  if (!clean) return
  const next = [clean, ...searchHistory.value.filter(item => item !== clean)].slice(0, 10)
  searchHistory.value = next
  try { localStorage.setItem(HISTORY_KEY, JSON.stringify(next)) } catch {}
}
function removeHistory(kw: string) {
  const index = searchHistory.value.indexOf(kw)
  void nextTick(() => {
    const buttons = document.querySelectorAll<HTMLButtonElement>('.search-history-row .history-chip-del')
    ;(buttons[Math.min(index, buttons.length - 1)] || searchInput.value)?.focus()
  })
  searchHistory.value = searchHistory.value.filter(item => item !== kw)
  try { localStorage.setItem(HISTORY_KEY, JSON.stringify(searchHistory.value)) } catch {}
}
function clearHistory() {
  searchHistory.value = []
  searchInput.value?.focus()
  try { localStorage.removeItem(HISTORY_KEY) } catch {}
}
function searchFromHistory(kw: string) {
  keyword.value = kw
  void search()
}

// 搜索范围折叠卡片与超时控制
const scopeExpanded = ref(false)
const timeoutSeconds = ref(0)
const activePreset = ref<'all' | 'top20' | 'top50' | 'group' | 'custom'>('all')
const selectedGroup = ref('')
const showPickerModal = ref(false)

// 书源挑选器弹窗内部状态（带搜索、分组过滤与分页）
const pickerQuery = ref('')
const pickerGroup = ref('')
const pickerPage = ref(1)
const pickerPageSize = 20

// 搜索结果分页状态（默认每页 10 条）
const resultPage = ref(1)
const resultPageSize = ref(10)
const hudExpanded = ref(false)
const viewMode = ref<'aggregated' | 'flat'>('aggregated')
const expandedWorks = ref<Record<string, boolean>>({})

function toggleWork(workKey: string) {
  expandedWorks.value[workKey] = !expandedWorks.value[workKey]
}
const sourceStatuses = ref<Record<string, SourceStatus>>({})
const completedSources = ref(0)
const totalSources = ref(0)
const currentSearchingSource = ref('')
const searchSeconds = ref(0)

let abortCtrl: AbortController | null = null
let timerId: ReturnType<typeof setInterval> | null = null

function normalizeMatchText(s: string): string {
  return (s || '')
    .toLowerCase()
    .trim()
    .replace(/[《》「」『』（）()【】\[\]：:·\s\t]+/g, '')
}

function scoreResult(item: SearchResult, kwRaw: string): number {
  const kw = normalizeMatchText(kwRaw)
  if (!kw) return 0
  const title = normalizeMatchText(item.title)
  const author = normalizeMatchText(item.author)
  if (!title) return 0
  if (title === kw) return 100
  if (title.startsWith(kw)) return 85
  if (title.includes(kw)) return 75
  if (author && author === kw) return 65
  if (author && author.includes(kw)) return 55
  if (title.length >= 2 && kw.includes(title)) return 40
  return 0
}

function isExactMatch(item: SearchResult): boolean {
  return scoreResult(item, searchedKeyword.value) === 100
}

function sortResultsByRelevance(list: SearchResult[], kw: string): SearchResult[] {
  return [...list].sort((a, b) => {
    const sa = scoreResult(a, kw)
    const sb = scoreResult(b, kw)
    if (sa !== sb) return sb - sa
    return (a.title?.length || 0) - (b.title?.length || 0)
  })
}

const enabled = computed(() => sources.value.filter(s => s.enabled))

const sourceGroups = computed(() => {
  const set = new Set<string>()
  for (const s of enabled.value) {
    if (s.group && s.group.trim()) set.add(s.group.trim())
  }
  return Array.from(set).sort()
})

const scopePresetLabel = computed(() => {
  if (activePreset.value === 'all') return '全部可用源'
  if (activePreset.value === 'top20') return '前 20 源'
  if (activePreset.value === 'top50') return '前 50 源'
  if (activePreset.value === 'group') return `分组：${selectedGroup.value || '全部'}`
  return `自定义 (${selected.value.length} 源)`
})

// 书源选择器弹窗内的过滤与分页
const filteredPickerSources = computed(() => {
  return enabled.value.filter(s => {
    if (pickerGroup.value && s.group !== pickerGroup.value) return false
    if (pickerQuery.value.trim()) {
      const q = pickerQuery.value.trim().toLowerCase()
      return s.name.toLowerCase().includes(q) || s.url.toLowerCase().includes(q)
    }
    return true
  })
})

const pickerTotalPages = computed(() => {
  return Math.max(1, Math.ceil(filteredPickerSources.value.length / pickerPageSize))
})

const pagedPickerSources = computed(() => {
  const start = (pickerPage.value - 1) * pickerPageSize
  return filteredPickerSources.value.slice(start, start + pickerPageSize)
})

// 作品聚合分组（按书名+作者合并同一作品的不同书源）
const aggregatedWorks = computed<AggregatedWork[]>(() => {
  if (!results.value.length) return []
  const map = new Map<string, AggregatedWork>()
  const list: AggregatedWork[] = []

  for (const item of results.value) {
    const normTitle = normalizeMatchText(item.title)
    const normAuthor = normalizeMatchText(item.author)
    const workKey = `${normTitle}:::${normAuthor}`

    let work = map.get(workKey)
    if (!work) {
      work = {
        workKey,
        title: item.title,
        author: item.author,
        normalizedAuthor: normAuthor,
        cover: item.cover,
        intro: item.intro,
        latestChapter: item.latestChapter,
        sources: [item],
        primarySource: item
      }
      map.set(workKey, work)
      list.push(work)
    } else {
      work.sources.push(item)
      if (added.value[key(item)] && !added.value[key(work.primarySource)]) {
        work.primarySource = item
        work.latestChapter = item.latestChapter
      }
      if ((!work.intro || work.intro === '暂无简介。') && item.intro) {
        work.intro = item.intro
      }
      if (!work.cover && item.cover) {
        work.cover = item.cover
      }
    }
  }
  return list
})

const totalWorkPages = computed(() => {
  return Math.max(1, Math.ceil(aggregatedWorks.value.length / resultPageSize.value))
})

const pagedWorks = computed(() => {
  const start = (resultPage.value - 1) * resultPageSize.value
  return aggregatedWorks.value.slice(start, start + resultPageSize.value)
})

// 搜索结果分页
const totalResultPages = computed(() => {
  return Math.max(1, Math.ceil(results.value.length / resultPageSize.value))
})

const totalDisplayPages = computed(() => {
  return viewMode.value === 'aggregated' ? totalWorkPages.value : totalResultPages.value
})

const pagedResults = computed(() => {
  const start = (resultPage.value - 1) * resultPageSize.value
  return results.value.slice(start, start + resultPageSize.value)
})

watch(pickerQuery, () => {
  pickerPage.value = 1
})
watch(pickerGroup, () => {
  pickerPage.value = 1
})

const progressPercent = computed(() => {
  if (!totalSources.value) return 0
  return Math.min(100, Math.round((completedSources.value / totalSources.value) * 100))
})

const hitSourcesCount = computed(() => {
  return Object.values(sourceStatuses.value).filter(s => s.status === 'success' && s.count > 0).length
})

const activeSearchingSources = computed(() => {
  return Object.values(sourceStatuses.value).filter(s => s.status === 'searching')
})

const filteredSourceStatuses = computed(() => {
  const list = Object.values(sourceStatuses.value)
  if (sourceFilter.value === 'failed') return failed.value
  if (sourceFilter.value === 'searching') {
    return searching.value ? activeSearchingSources.value : []
  }
  if (sourceFilter.value === 'hasBooks') {
    const hits = list.filter(s => s.status === 'success' && s.count > 0)
    return hits
  }
  return list
})

const key = (r: SearchResult) => `${r.sourceId}:${r.url}`
let shelfVersion = 0
async function syncShelf() {
  const version = ++shelfVersion
  try {
    await loadShelf()
    if (!loaded.value) {
      shelfUnavailable.value = true
      return
    }
    const books = shelf.value
    if (version !== shelfVersion) return
    const shelfMap: Record<string, string> = {}
    for (const b of books || []) {
      if (b.sourceId && b.url) shelfMap[`${b.sourceId}:${b.url}`] = b.id
    }
    added.value = shelfMap
    shelfUnavailable.value = false
  } catch {
    if (version === shelfVersion) shelfUnavailable.value = true
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    sources.value = await api<Source[]>('/sources?brief=1&enabled=true') || []
    applyPreset('all')
  } catch (e) {
    error.value = `加载书源列表失败：${message(e)}`
  } finally {
    loading.value = false
    if (pendingAutoSearch.value && keyword.value.trim() && enabled.value.length) {
      pendingAutoSearch.value = false
      void search()
    }
  }
}

function applyPreset(preset: 'all' | 'top20' | 'top50' | 'group' | 'custom') {
  activePreset.value = preset
  const all = enabled.value
  if (preset === 'all') {
    selected.value = all.map(s => s.id)
  } else if (preset === 'top20') {
    selected.value = all.slice(0, 20).map(s => s.id)
  } else if (preset === 'top50') {
    selected.value = all.slice(0, 50).map(s => s.id)
  } else if (preset === 'group') {
    if (selectedGroup.value) {
      selected.value = all.filter(s => s.group === selectedGroup.value).map(s => s.id)
    }
  }
}

function onGroupSelectChange(e: Event) {
  const g = (e.target as HTMLSelectElement).value
  selectedGroup.value = g
  if (g) {
    activePreset.value = 'group'
    applyPreset('group')
  } else {
    applyPreset('all')
  }
}

const pickerDialog = ref<HTMLElement>()
let pickerSnapshot: { ids: string[]; preset: typeof activePreset.value } | undefined
let pickerTrigger: HTMLElement | null = null
watch(showPickerModal, open => {
  if (open) pickerDialog.value?.querySelector('input')?.focus()
  else {
    if (pickerSnapshot) {
      selected.value = pickerSnapshot.ids
      activePreset.value = pickerSnapshot.preset
    }
    if (pickerTrigger?.isConnected) pickerTrigger.focus()
  }
}, { flush: 'post' })

function openPicker() {
  pickerTrigger = document.activeElement as HTMLElement
  pickerSnapshot = { ids: [...selected.value], preset: activePreset.value }
  pickerPage.value = 1
  pickerQuery.value = ''
  pickerGroup.value = selectedGroup.value || ''
  showPickerModal.value = true
}

function togglePickerSource(sourceId: string) {
  const idx = selected.value.indexOf(sourceId)
  if (idx >= 0) {
    selected.value.splice(idx, 1)
  } else {
    selected.value.push(sourceId)
  }
  activePreset.value = 'custom'
}

function selectCurrentPickerPage() {
  const pageIds = pagedPickerSources.value.map(s => s.id)
  const set = new Set([...selected.value, ...pageIds])
  selected.value = Array.from(set)
  activePreset.value = 'custom'
}

function deselectCurrentPickerPage() {
  const pageIds = new Set(pagedPickerSources.value.map(s => s.id))
  selected.value = selected.value.filter(id => !pageIds.has(id))
  activePreset.value = 'custom'
}

function clearPickerSelection() {
  selected.value = []
  activePreset.value = 'custom'
}

function selectAllPickerSources() {
  selected.value = enabled.value.map(s => s.id)
  activePreset.value = 'all'
}

function confirmPicker() {
  pickerSnapshot = undefined
  showPickerModal.value = false
}

function stopSearch() {
  if (abortCtrl) {
    abortCtrl.abort()
    abortCtrl = null
  }
  if (timerId) {
    clearInterval(timerId)
    timerId = null
  }
  searching.value = false
  stopped.value = true
  currentSearchingSource.value = ''
  searched.value = true
}

function handleKeydown(e: KeyboardEvent) {
  if (e.isComposing) return
  if (e.key === 'Tab' && pickerDialog.value) {
    const controls = pickerDialog.value.querySelectorAll<HTMLElement>('input,select,button:not(:disabled)')
    const first = controls[0], last = controls[controls.length - 1]
    if (document.activeElement === (e.shiftKey ? first : last)) {
      e.preventDefault()
      ;(e.shiftKey ? last : first).focus()
    }
  }
  if (e.key === 'Escape') {
    if (showPickerModal.value) {
      showPickerModal.value = false
    } else if (searching.value) {
      stopSearch()
    }
  }
}

function changeResultPage(p: number) {
  if (p < 1 || p > totalDisplayPages.value) return
  resultPage.value = p
  const el = document.getElementById('search-results-anchor')
  if (el) {
    el.focus({ preventScroll: true })
    el.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
  }
}

function mergeResults(items: SearchResult[], kw: string) {
  const merged = new Map(results.value.map(item => [key(item), item]))
  for (const item of items) {
    if (scoreResult(item, kw) > 0) merged.set(key(item), item)
  }
  results.value = sortResultsByRelevance([...merged.values()], kw)
}

let lastScope: string[] | undefined
async function search(retry?: 'all' | 'failed') {
  if (loading.value || !enabled.value.length) return
  if (searching.value) {
    if (keyword.value.trim() === searchedKeyword.value) return
    stopSearch()
  }
  const kw = retry ? searchedKeyword.value : keyword.value.trim()
  if (!kw) return
  if (!retry && activePreset.value !== 'all' && !selected.value.length) {
    error.value = '当前筛选范围内没有可用书源，请切换为「全部可用源」或在书源管理中启用书源。'
    return
  }

  if (!retry) {
    lastScope = activePreset.value === 'all' ? undefined : selected.value.slice(0, 1000)
    pushHistory(kw)
    results.value = []
    expandedWorks.value = {}
    resultPage.value = 1
    savedTop = 0
  }
  const targetIds = retry === 'failed' ? failed.value.map(s => s.id).slice(0, 1000) : lastScope
  if (targetIds && !targetIds.length) return
  requestError.value = ''
  fallbackUsed.value = false

  searching.value = true
  stopped.value = false
  error.value = ''
  searched.value = false
  searchedKeyword.value = kw
  completedSources.value = 0
  totalSources.value = targetIds ? targetIds.length : enabled.value.length
  searchSeconds.value = 0
  sourceFilter.value = 'hasBooks'

  const statuses: Record<string, SourceStatus> = retry === 'failed' ? { ...sourceStatuses.value } : {}
  for (const sid of (targetIds || enabled.value.map(s => s.id))) {
    statuses[sid] = {
      id: sid,
      name: sourceNames.value.get(sid)?.trim() || sid,
      status: 'pending',
      count: 0
    }
  }
  sourceStatuses.value = statuses

  if (timerId) clearInterval(timerId)
  const startTime = Date.now()
  timerId = setInterval(() => {
    searchSeconds.value = Math.round(((Date.now() - startTime) / 1000) * 10) / 10
  }, 500)

  const request = new AbortController()
  abortCtrl = request
  let done = false

  try {
    await streamSearch(
      { keyword: kw, sourceIds: targetIds, timeoutSeconds: timeoutSeconds.value },
      {
        onStart: (data: StreamSearchStart) => {
          if (request.signal.aborted) return
          totalSources.value = data.total
          if (data.total === 0) {
            error.value = '当前没有已启用的书源，请先前往「书源管理」导入并启用书源。'
          }
        },
        onProgress: (p: StreamSearchProgress) => {
          if (request.signal.aborted) return
          completedSources.value = Math.max(completedSources.value, p.completed || 0)
          currentSearchingSource.value = p.sourceName
          if (!sourceStatuses.value[p.sourceId]) {
            sourceStatuses.value[p.sourceId] = {
              id: p.sourceId,
              name: p.sourceName || p.sourceId,
              status: p.status,
              count: p.count ?? 0,
              error: p.error
            }
          } else {
            const target = sourceStatuses.value[p.sourceId]
            target.status = p.status
            if (p.count !== undefined) target.count = p.count
            if (p.error) target.error = p.error
          }

          if (p.results?.length) mergeResults(p.results, kw)
        },
        onDone: data => {
          if (request.signal.aborted) return
          done = true
          completedSources.value = data.completed
          totalSources.value = data.total
        }
      },
      request.signal
    )
    if (!done && !request.signal.aborted) requestError.value = '搜索连接中断，已保留收到的结果。'
  } catch (e: any) {
    if (request.signal.aborted) {
      return
    }
    try {
      const fallback = await api<SearchResult[]>('/search', 'POST', {
        keyword: kw,
        sourceIds: targetIds,
        timeoutSeconds: timeoutSeconds.value
      }) || []
      if (request.signal.aborted) return
      mergeResults(fallback, kw)
      fallbackUsed.value = true
    } catch (err) {
      if (request.signal.aborted) return
      requestError.value = message(err)
    }
  } finally {
    if (!request.signal.aborted) {
      searchSeconds.value = Math.round((Date.now() - startTime) / 100) / 10
      searching.value = false
      searched.value = true
      currentSearchingSource.value = ''
      if (timerId) {
        clearInterval(timerId)
        timerId = null
      }
      abortCtrl = null
    }
  }
}

async function add(result: SearchResult) {
  if (adding.value || readingKey.value) return
  const k = key(result)
  adding.value = k
  error.value = ''
  const slowTimer = setTimeout(() => {
    if (adding.value === k) {
      error.value = '正在加载目录…'
    }
  }, 10000)
  try {
    const epoch = session.value
    const book = await api<Book>('/books/online', 'POST', result)
    updateShelf(epoch, book.id, book)
    shelfVersion++
    added.value[k] = book.id
    if (error.value === '正在加载目录…') error.value = ''
  } catch (e) {
    error.value = message(e)
  } finally {
    clearTimeout(slowTimer)
    adding.value = ''
  }
}

async function readNow(result: SearchResult) {
  if (adding.value || readingKey.value) return
  const origin = location.hash
  const k = key(result)
  if (added.value[k]) {
    location.hash = `/read/${id(added.value[k])}`
    return
  }
  readingKey.value = k
  error.value = ''
  const slowTimer = setTimeout(() => {
    if (readingKey.value === k) {
      error.value = '正在加载正文…'
    }
  }, 10000)
  try {
    const epoch = session.value
    const book = await api<Book>('/books/online', 'POST', result)
    updateShelf(epoch, book.id, book)
    shelfVersion++
    added.value[k] = book.id
    if (error.value === '正在加载正文…') error.value = ''
    if (location.hash === origin && active) location.hash = `/read/${id(book.id)}`
  } catch (e) {
    error.value = message(e)
  } finally {
    clearTimeout(slowTimer)
    readingKey.value = ''
  }
}

let active = false
let savedTop = 0
let lastHash = ''
function rememberScroll() {
  savedTop = window.scrollY
}
function detachScroll() {
  active = false
  window.removeEventListener('before-route-change', rememberScroll)
}
function applyHashQuery() {
  const hash = location.hash || ''
  if (hash.split('?')[0] !== '#/search') return
  if (lastHash === hash) return
  lastHash = hash
  pendingAutoSearch.value = false
  const qIdx = hash.indexOf('?')
  if (qIdx < 0) return
  const params = new URLSearchParams(hash.slice(qIdx + 1))
  const q = params.get('q')?.trim()
  const auto = params.get('auto') === '1'
  if (q) {
    const changed = q !== keyword.value || q !== searchedKeyword.value
    keyword.value = q
    if (auto && (changed || !searched.value)) {
      if (loading.value) {
        pendingAutoSearch.value = true
      } else if (enabled.value.length) {
        void search()
      }
    }
  }
}

onMounted(() => {
  applyHashQuery()
  load()
  window.addEventListener('keydown', handleKeydown)
  window.addEventListener('hashchange', applyHashQuery)
})

// Cached searches keep their results and in-flight request, not global UI handlers.
onActivated(() => {
  active = true
  void syncShelf()
  applyHashQuery()
  window.addEventListener('before-route-change', rememberScroll)
  window.scrollTo({ top: savedTop, behavior: 'instant' })
  window.addEventListener('keydown', handleKeydown)
  window.addEventListener('hashchange', applyHashQuery)
})
onDeactivated(() => {
  window.removeEventListener('keydown', handleKeydown)
  detachScroll()
  window.removeEventListener('hashchange', applyHashQuery)
  showPickerModal.value = false
})

onUnmounted(() => {
  detachScroll()
  if (timerId) clearInterval(timerId)
  if (abortCtrl) abortCtrl.abort()
  window.removeEventListener('keydown', handleKeydown)
  window.removeEventListener('hashchange', applyHashQuery)
})
</script>

<template>
  <header class="page-header search-page-header">
    <div>
      <h1>搜索</h1>
    </div>
    <Globe2 class="header-symbol" :size="38" :stroke-width="1.2" />
  </header>

  <form role="search" class="panel search-panel" @submit.prevent="search()">
    <!-- 高对比度一体化搜书输入框（放大镜与输入框合体） -->
    <div class="search-bar-row">
      <div class="search-input-box">
        <span class="search-icon-slot" aria-hidden="true">
          <Search :size="20" />
        </span>
        <input
          v-model="keyword"
          ref="searchInput"
          enterkeyhint="search"
          autocomplete="off"
          @keydown.esc="!$event.isComposing && !searching && clearKeyword()"
          required
          aria-label="搜索书名或作者"
          placeholder="搜索书名或作者…"
        />
        <button
          v-if="keyword && !searching"
          type="button"
          class="search-clear-btn"
          aria-label="清空输入"
          @click="clearKeyword"
        >
          <X :size="16" />
        </button>
      </div>

      <button
        v-if="searching"
        type="button"
        class="search-stop-btn search-main-btn"
        @click="stopSearch"
      >
        <Square :size="16" />
        <span>停止搜索</span>
      </button>
      <button
        v-else
        type="submit"
        class="primary search-main-btn"
        :disabled="!keyword.trim() || loading || !selected.length"
      >
        <span>搜索</span>
        <ArrowRight :size="18" />
      </button>
    </div>

    <!-- 最近搜索历史胶囊 -->
    <div v-if="searchHistory.length" class="search-history-row">
      <span class="search-history-label"><Clock :size="12" /> 最近</span>
      <div class="search-history-pills">
        <span v-for="h in searchHistory" :key="h" class="history-chip">
          <button type="button" class="history-chip-text" :title="h" :disabled="loading || !enabled.length" @click="searchFromHistory(h)">{{ h }}</button>
          <button type="button" class="history-chip-del" :aria-label="`删除历史 ${h}`" @click.stop="removeHistory(h)">
            <X :size="11" />
          </button>
        </span>
      </div>
      <button type="button" class="history-clear-btn" @click="clearHistory">清空</button>
    </div>

    <!-- 上下折叠式「搜索范围与超时设置」卡片 -->
    <div class="scope-collapse-card">
      <button
        type="button"
        class="scope-collapse-header"
        :aria-expanded="scopeExpanded"
        @click="scopeExpanded = !scopeExpanded"
      >
        <div class="scope-header-left">
          <SlidersHorizontal :size="15" class="scope-header-icon" />
          <span class="scope-header-title">筛选</span>
          <span class="scope-summary-pill">
            {{ scopePresetLabel }} · {{ selected.length }}/{{ enabled.length }} 源
          </span>
          <span class="scope-summary-pill muted-pill">
            <Clock :size="12" /> {{ timeoutSeconds === 0 ? '不限超时' : `${timeoutSeconds}s` }}
          </span>
        </div>
        <div class="scope-header-right">
          <span>{{ scopeExpanded ? '收起' : '调整' }}</span>
          <ChevronUp v-if="scopeExpanded" :size="16" />
          <ChevronDown v-else :size="16" />
        </div>
      </button>

      <div v-show="scopeExpanded" class="scope-collapse-body">
        <div class="scope-setting-row">
          <span class="scope-row-label">范围</span>
          <div class="source-scope-presets">
            <button
              type="button"
              :class="['scope-tab-btn', { active: activePreset === 'all' }]"
              :aria-pressed="activePreset === 'all'"
              :disabled="searching || !enabled.length"
              @click="applyPreset('all')"
            >
              <Globe2 :size="13" class="scope-btn-icon" /> 全部 ({{ enabled.length }})
            </button>
            <button
              type="button"
              :class="['scope-tab-btn', { active: activePreset === 'top20' }]"
              :aria-pressed="activePreset === 'top20'"
              :disabled="searching || !enabled.length"
              @click="applyPreset('top20')"
            >
              <Zap :size="13" class="scope-btn-icon" /> 前 20
            </button>
            <button
              type="button"
              :class="['scope-tab-btn', { active: activePreset === 'top50' }]"
              :aria-pressed="activePreset === 'top50'"
              :disabled="searching || !enabled.length"
              @click="applyPreset('top50')"
            >
              <Radio :size="13" class="scope-btn-icon" /> 前 50
            </button>

            <select
              v-if="sourceGroups.length"
              class="scope-group-select"
              :value="activePreset === 'group' ? selectedGroup : ''"
              :disabled="searching"
              aria-label="按书源分组筛选"
              @change="onGroupSelectChange"
            >
              <option value="">按分组筛选…</option>
              <option v-for="g in sourceGroups" :key="g" :value="g">
                {{ g }} ({{ enabled.filter(s => s.group === g).length }})
              </option>
            </select>

            <button
              type="button"
              :class="['scope-tab-btn', 'picker-trigger-btn', { active: activePreset === 'custom' }]"
              :aria-pressed="activePreset === 'custom'"
              :disabled="searching || !enabled.length"
              @click="openPicker"
            >
              <SlidersHorizontal :size="14" />
              自定义
              <span v-if="activePreset === 'custom'" class="picker-count-tag">
                {{ selected.length }}
              </span>
            </button>
          </div>
        </div>

        <div class="scope-setting-row">
          <span class="scope-row-label">超时</span>
          <div class="source-scope-presets">
            <button
              v-for="opt in [
                { val: 0, label: '不限' },
                { val: 15, label: '15s' },
                { val: 25, label: '25s' },
                { val: 35, label: '35s' }
              ]"
              :key="opt.val"
              type="button"
              :class="['scope-tab-btn', { active: timeoutSeconds === opt.val }]"
              :disabled="searching"
              :aria-pressed="timeoutSeconds === opt.val"
              @click="timeoutSeconds = opt.val"
            >
              {{ opt.label }}
            </button>
          </div>
        </div>
      </div>

      <p v-if="loading" role="status" class="scope-empty-tip muted">加载中…</p>
      <p v-else-if="!enabled.length && !error" class="scope-empty-tip muted">
        暂无可用书源，请前往 <a href="#/sources" class="accent-link">书源管理</a> 导入。
      </p>
      <p v-else-if="enabled.length && !selected.length" class="scope-empty-tip">尚未选择书源。<button type="button" class="text-button" @click="applyPreset('all')">选择全部</button></p>
      <p v-else-if="activePreset !== 'all' && selected.length > 1000" class="scope-empty-tip">本次仅检索前 1000 个已选书源。</p>
    </div>
  </form>

  <div v-if="error" class="error" role="alert">
    {{ error }}
    <button v-if="!sources.length" class="text-button" @click="load">重新读取书源</button>
  </div>

  <!-- 简洁清爽的检索进度与动态面板 -->
  <p v-if="shelfUnavailable" role="status">书架同步失败，标识可能不完整。<button class="text-button" @click="syncShelf">重新同步</button></p>
  <section v-if="searching || searched" class="search-hud">
    <div class="search-hud-header">
      <div class="search-hud-status">
        <span v-if="searching" class="search-pulse-dot"></span>
        <Check v-else-if="!stopped && !requestError && !failed.length" :size="18" class="hud-icon-success" />
        <AlertCircle v-else :size="18" class="hud-icon-warn" />
        <span v-if="searching">
          正在检索《<strong>{{ searchedKeyword }}</strong>》
          <small class="muted">
            ({{ completedSources }}/{{ totalSources }} 源 · {{ searchSeconds }}s · 已找到 {{ viewMode === "aggregated" ? aggregatedWorks.length : results.length }})
          </small>
        </span>
        <span v-else role="status">{{ stopped ? '已停止' : requestError ? '未完成' : '检索结束' }} · 《{{ searchedKeyword }}》 · {{ aggregatedWorks.length }} 部作品 · {{ searchSeconds }}s</span>
      </div>
      <div v-if="!fallbackUsed" class="search-hud-actions">
        <button
          type="button"
          class="hud-expand-toggle-btn"
          @click="hudExpanded = !hudExpanded"
          :aria-expanded="hudExpanded"
        >
          <span>{{ hudExpanded ? '收起动态' : '书源动态' }}</span>
          <ChevronUp v-if="hudExpanded" :size="14" />
          <ChevronDown v-else :size="14" />
        </button>
      </div>
    </div>

    <p v-if="requestError" role="alert">{{ requestError }}</p>
    <p v-if="fallbackUsed">已使用普通搜索，无法获取本次逐源状态。</p>
    <div v-if="!searching && !fallbackUsed && (failed.length || requestError || stopped)" class="retry-row">
      <button v-if="requestError || stopped" type="button" class="secondary" @click="search('all')">重新检索原范围</button>
      <button v-else type="button" class="secondary" @click="search('failed')">重试失败书源 ({{ Math.min(1000, failed.length) }})</button>
    </div>
    <div v-if="!fallbackUsed" class="stream-progress-track" role="progressbar" aria-label="本次检索进度" :aria-valuenow="progressPercent">
      <div
        class="stream-progress-fill"
        :style="{ width: `${progressPercent}%` }"
      ></div>
    </div>

    <!-- 展开后的精简书源动态卡片 -->
    <div v-if="hudExpanded && !fallbackUsed" class="search-hud-details">
      <div class="hud-stat-grid">
        <div class="hud-stat-card">
          <span class="hud-stat-label">本次进度</span>
          <strong class="hud-stat-val">{{ completedSources }} / {{ totalSources }}</strong>
        </div>
        <div class="hud-stat-card">
          <span class="hud-stat-label">命中书源</span>
          <strong class="hud-stat-val success">{{ hitSourcesCount }} 个</strong>
        </div>
        <div class="hud-stat-card">
          <span class="hud-stat-label">匹配书籍</span>
          <strong class="hud-stat-val highlight">{{ results.length }} 本</strong>
        </div>
      </div>

      <div class="stream-filter-bar">
        <span class="stream-filter-label">查看书源：</span>
        <button
          type="button"
          :class="['filter-pill', { active: sourceFilter === 'hasBooks' }]"
          :aria-pressed="sourceFilter === 'hasBooks'"
          @click="sourceFilter = 'hasBooks'"
        >
          有结果 ({{ hitSourcesCount }})
        </button>
        <button
          v-if="searching || sourceFilter === 'searching'"
          type="button"
          :class="['filter-pill', { active: sourceFilter === 'searching' }]"
          :aria-pressed="sourceFilter === 'searching'"
          @click="sourceFilter = 'searching'"
        >
          检索中 ({{ searching ? activeSearchingSources.length : 0 }})
        </button>
        <button type="button" :class="['filter-pill', { active: sourceFilter === 'failed' }]" :aria-pressed="sourceFilter === 'failed'" @click="sourceFilter = 'failed'">失败或超时 ({{ failed.length }})</button>
        <button
          type="button"
          :class="['filter-pill', { active: sourceFilter === 'all' }]"
          :aria-pressed="sourceFilter === 'all'"
          @click="sourceFilter = 'all'"
        >
          全部已选 ({{ Object.keys(sourceStatuses).length }})
        </button>
      </div>

      <div v-if="filteredSourceStatuses.length" class="stream-source-flow" tabindex="0" aria-label="书源状态列表">
        <span
          v-for="s in filteredSourceStatuses"
          :key="s.id"
          :class="[
            'stream-badge',
            s.status === 'searching' ? 'searching' :
            s.status === 'success' && s.count > 0 ? 'success' : 'empty'
          ]"
        >
          <LoaderCircle v-if="searching && s.status === 'searching'" class="spin" :size="12" />
          <Check v-else-if="s.status === 'success' && s.count > 0" :size="12" />
          <span class="stream-badge-name">{{ s.name }}</span>
          <strong v-if="s.count > 0">+{{ s.count }}</strong>
          <span v-else>{{ s.status === 'timeout' ? '超时' : s.status === 'error' ? '失败' : s.status === 'success' ? '无结果' : !searching ? '未完成' : s.status === 'pending' ? '等待' : '检索中' }}</span>
          <span v-if="s.error">{{ s.error }}</span>
        </span>
      </div>
      <p v-else class="muted" style="font-size: 12px;">暂无符合当前筛选条件的书源。</p>
    </div>
  </section>

  <!-- 搜索中首批等待骨架屏 -->
  <div v-if="searching && results.length === 0" class="search-skeleton-container">
    <div class="search-skeleton-tip">
      <Radio class="spin" :size="16" style="color: var(--accent);" />
      <span>正在检索《{{ searchedKeyword }}》…</span>
    </div>
    <div class="search-skeleton-grid">
      <div v-for="n in 4" :key="n" class="skeleton-card">
        <div class="skeleton-cover skeleton-shimmer"></div>
        <div class="skeleton-content">
          <div class="skeleton-line title skeleton-shimmer"></div>
          <div class="skeleton-line author skeleton-shimmer"></div>
          <div class="skeleton-line desc skeleton-shimmer"></div>
          <div class="skeleton-line btn skeleton-shimmer"></div>
        </div>
      </div>
    </div>
  </div>

  <!-- 锚点 -->
  <div id="search-results-anchor" tabindex="-1"></div>

  <!-- 搜索结果列表（按匹配度精准排序 + 分页器） -->
  <template v-if="results.length > 0">
    <div class="section-heading search-result-head">
      <div class="search-head-left">
        <h2>
          搜索结果 <span class="count">{{ viewMode === 'aggregated' ? aggregatedWorks.length : results.length }}</span>
        </h2>
        <span class="muted">
          {{ viewMode === 'aggregated' ? '按书名和作者合并，优先显示已加书架的来源' : '按来源分别展示' }}
        </span>
      </div>

      <div class="search-view-mode-tabs">
        <button
          type="button"
          :class="['mode-tab-btn', { active: viewMode === 'aggregated' }]"
          :aria-pressed="viewMode === 'aggregated'"
          @click="viewMode = 'aggregated'; resultPage = 1"
          title="聚合展示"
        >
          <Layers :size="14" />
          <span>聚合 ({{ aggregatedWorks.length }})</span>
        </button>
        <button
          type="button"
          :class="['mode-tab-btn', { active: viewMode === 'flat' }]"
          :aria-pressed="viewMode === 'flat'"
          @click="viewMode = 'flat'; resultPage = 1"
          title="平铺展示"
        >
          <ListFilter :size="14" />
          <span>平铺 ({{ results.length }})</span>
        </button>
      </div>

      <div class="result-pagination-ctrls">
        <label class="page-size-label">
          <span>每页</span>
          <select v-model.number="resultPageSize" class="page-size-select" @change="resultPage = 1">
            <option :value="5">5 条</option>
            <option :value="10">10 条</option>
            <option :value="20">20 条</option>
            <option :value="50">50 条</option>
          </select>
        </label>
        <span class="page-current-info">第 {{ resultPage }} / {{ totalDisplayPages }} 页</span>
      </div>
    </div>

    <!-- 1. 作品聚合视图 (默认推荐) -->
    <div v-if="viewMode === 'aggregated'" class="result-grid aggregated-work-grid">
      <article
        v-for="(work, index) in pagedWorks"
        :key="work.workKey"
        class="panel result-card aggregated-card"
      >
        <BookCover :title="work.title" :index="index + (resultPage - 1) * resultPageSize" />
        <div class="result-card-body">
          <div class="result-card-tags">
            <span v-if="isExactMatch(work.primarySource)" class="exact-match-badge">
              <Sparkles :size="11" /> 精准匹配
            </span>
            <span class="tag source-count-tag">
              {{ work.sources.length }} 条来源
            </span>
            <span class="tag best-source-tag">
              {{ sourceLabel(work.primarySource) }}
            </span>
            <span v-if="added[key(work.primarySource)]" class="added-badge">已在书架</span>
          </div>
          <h2>{{ work.title }}</h2>
          <p class="muted result-author">{{ work.author || '佚名' }}</p>
          <div v-if="work.latestChapter" class="result-latest-chapter" :title="`最新章节：${work.latestChapter}`">
            <span class="latest-chapter-tag">
              <Clock :size="12" class="latest-chapter-icon" />
              最新
            </span>
            <span class="latest-chapter-title">{{ work.latestChapter }}</span>
          </div>
          <p class="result-intro">{{ work.intro || '暂无简介。' }}</p>
          <div class="result-card-action">
            <template v-if="added[key(work.primarySource)]">
              <a
                class="button primary"
                :href="`#/read/${id(added[key(work.primarySource)])}`"
              >
                <BookOpen :size="16" />
                立即阅读
              </a>
              <a
                class="button secondary"
                :href="`#/book/${id(added[key(work.primarySource)])}`"
              >
                <Check :size="15" />
                已加书架
              </a>
            </template>
            <template v-else>
              <button
                type="button"
                class="primary"
                :disabled="!!adding || !!readingKey"
                @click="readNow(work.primarySource)"
              >
                <LoaderCircle v-if="readingKey === key(work.primarySource)" class="spin" :size="16" />
                <BookOpen v-else :size="16" />
                立即阅读
              </button>
              <button
                type="button"
                class="secondary"
                :disabled="!!adding || !!readingKey"
                @click="add(work.primarySource)"
              >
                <LoaderCircle v-if="adding === key(work.primarySource)" class="spin" :size="16" />
                <Plus v-else :size="16" />
                加入书架
              </button>
            </template>
            <button
              type="button"
              class="button secondary toggle-sources-btn"
              @click="toggleWork(work.workKey)"
              :aria-expanded="!!expandedWorks[work.workKey]"
            >
              <span>{{ expandedWorks[work.workKey] ? '收起' : `查看来源 (${work.sources.length})` }}</span>
              <ChevronUp v-if="expandedWorks[work.workKey]" :size="14" />
              <ChevronDown v-else :size="14" />
            </button>
          </div>

          <!-- 聚合卡片内嵌各书源对比列表 -->
          <div v-if="expandedWorks[work.workKey]" class="nested-sources-drawer">
            <div class="nested-sources-header">
              <span class="nested-title">来源列表 ({{ work.sources.length }})：</span>
            </div>
            <div class="nested-sources-list">
              <div
                v-for="srcResult in work.sources"
                :key="key(srcResult)"
                class="nested-source-row"
              >
                <div class="nested-source-info">
                  <div class="nested-source-name-wrap">
                    <strong class="nested-source-name">
                      {{ sourceLabel(srcResult) }}
                    </strong>
                    <span v-if="srcResult === work.primarySource" class="primary-badge">默认</span>
                  </div>
                  <span v-if="srcResult.latestChapter" class="nested-latest-chapter" :title="srcResult.latestChapter">
                    <Clock :size="11" /> {{ srcResult.latestChapter }}
                  </span>
                </div>
                <div class="nested-source-actions">
                  <template v-if="added[key(srcResult)]">
                    <a :href="`#/read/${id(added[key(srcResult)])}`" class="button primary small-btn">
                      <BookOpen :size="13" /> 阅读
                    </a>
                    <span class="added-badge">已加书架</span>
                  </template>
                  <template v-else>
                    <button
                      type="button"
                      class="primary small-btn"
                      :disabled="!!adding || !!readingKey"
                      @click="readNow(srcResult)"
                    >
                      <LoaderCircle v-if="readingKey === key(srcResult)" class="spin" :size="13" />
                      <BookOpen v-else :size="13" />
                      阅读
                    </button>
                    <button
                      type="button"
                      class="secondary small-btn"
                      :disabled="!!adding || !!readingKey"
                      @click="add(srcResult)"
                    >
                      <LoaderCircle v-if="adding === key(srcResult)" class="spin" :size="13" />
                      <Plus v-else :size="13" />
                      加书架
                    </button>
                  </template>
                </div>
              </div>
            </div>
          </div>
        </div>
      </article>
    </div>

    <!-- 2. 全部来源平铺视图 -->
    <div v-else class="result-grid">
      <article
        v-for="(result, index) in pagedResults"
        :key="key(result)"
        class="panel result-card"
      >
        <BookCover :title="result.title" :index="index + (resultPage - 1) * resultPageSize" />
        <div class="result-card-body">
          <div class="result-card-tags">
            <span v-if="isExactMatch(result)" class="exact-match-badge">
              <Sparkles :size="11" /> 精准匹配
            </span>
            <span class="tag">
              {{ sourceLabel(result) }}
            </span>
            <span v-if="added[key(result)]" class="added-badge">已在书架</span>
          </div>
          <h2>{{ result.title }}</h2>
          <p class="muted result-author">{{ result.author || '佚名' }}</p>
          <div v-if="result.latestChapter" class="result-latest-chapter" :title="`最新章节：${result.latestChapter}`">
            <span class="latest-chapter-tag">
              <Clock :size="12" class="latest-chapter-icon" />
              最新
            </span>
            <span class="latest-chapter-title">{{ result.latestChapter }}</span>
          </div>
          <p class="result-intro">{{ result.intro || '暂无简介。' }}</p>
          <div class="result-card-action">
            <template v-if="added[key(result)]">
              <a
                class="button primary"
                :href="`#/read/${id(added[key(result)])}`"
              >
                <BookOpen :size="16" />
                立即阅读
              </a>
              <a
                class="button secondary"
                :href="`#/book/${id(added[key(result)])}`"
              >
                <Check :size="15" />
                已加书架
              </a>
            </template>
            <template v-else>
              <button
                type="button"
                class="primary"
                :disabled="!!adding || !!readingKey"
                @click="readNow(result)"
              >
                <LoaderCircle v-if="readingKey === key(result)" class="spin" :size="16" />
                <BookOpen v-else :size="16" />
                立即阅读
              </button>
              <button
                type="button"
                class="secondary"
                :disabled="!!adding || !!readingKey"
                @click="add(result)"
              >
                <LoaderCircle v-if="adding === key(result)" class="spin" :size="16" />
                <Plus v-else :size="16" />
                加入书架
              </button>
            </template>
          </div>
        </div>
      </article>
    </div>

    <!-- 搜索结果分页导航栏 -->
    <div v-if="totalDisplayPages > 1" class="pagination-bar">
      <div class="pagination-info">
        <span>第 <strong>{{ resultPage }}</strong> / {{ totalDisplayPages }} 页（共 {{ viewMode === 'aggregated' ? aggregatedWorks.length : results.length }} {{ viewMode === 'aggregated' ? '部作品' : '条结果' }}）</span>
      </div>
      <div class="pagination-controls">
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="resultPage <= 1"
          @click="changeResultPage(1)"
        >
          首页
        </button>
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="resultPage <= 1"
          @click="changeResultPage(resultPage - 1)"
        >
          <ChevronLeft :size="16" />
          上一页
        </button>
        <span class="pagination-current">{{ resultPage }}</span>
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="resultPage >= totalDisplayPages"
          @click="changeResultPage(resultPage + 1)"
        >
          下一页
          <ChevronRight :size="16" />
        </button>
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="resultPage >= totalDisplayPages"
          @click="changeResultPage(totalDisplayPages)"
        >
          末页
        </button>
      </div>
    </div>
  </template>

  <section v-else-if="searched && !searching && !error" class="empty">
    <Search :size="32" />
    <h2>{{ stopped || requestError ? '检索未完成' : `未找到与《${searchedKeyword}》匹配的书籍` }}</h2>
    <p>试试更短的书名、作者名，或扩大检索范围。</p>
    <button type="button" class="secondary" @click="searchInput?.focus(); searchInput?.select()">修改关键词</button>
  </section>
  <section v-else-if="!searched && !searching && !loading && enabled.length" class="empty">
    <Search :size="32" />
    <h2>输入书名或作者开始搜索</h2>
    <a href="#/ranking" class="button secondary">去榜单找书</a>
  </section>

  <!-- 自定义分页挑选器弹窗 (Modal) -->
  <div v-if="showPickerModal" class="modal-backdrop" @click.self="showPickerModal = false">
    <div ref="pickerDialog" class="modal picker-modal panel" role="dialog" aria-modal="true" aria-labelledby="picker-modal-title">
      <div class="modal-header">
        <div class="modal-title-wrap">
          <SlidersHorizontal :size="18" style="color: var(--accent);" />
          <h2 id="picker-modal-title">选择书源</h2>
          <span class="picker-selected-badge">
            已勾选 {{ selected.length }} / {{ enabled.length }} 个源
          </span>
        </div>
        <button type="button" class="icon-button" @click="showPickerModal = false" aria-label="关闭弹窗">
          <X :size="18" />
        </button>
      </div>

      <div class="picker-toolbar">
        <div class="picker-search-input">
          <Search :size="16" />
          <input
            v-model="pickerQuery"
            placeholder="按书源名称或网址快速搜索…"
            aria-label="搜索书源"
          />
        </div>

        <select v-model="pickerGroup" class="picker-group-select" aria-label="分组筛选">
          <option value="">全部分组</option>
          <option v-for="g in sourceGroups" :key="g" :value="g">
            {{ g }}
          </option>
        </select>
      </div>

      <div class="picker-batch-bar">
        <span class="picker-batch-info">
          匹配到 {{ filteredPickerSources.length }} 个可用书源
        </span>
        <div class="picker-batch-actions">
          <button type="button" class="text-button" @click="selectCurrentPickerPage">
            勾选本页
          </button>
          <button type="button" class="text-button" @click="deselectCurrentPickerPage">
            取消本页
          </button>
          <button type="button" class="text-button" @click="selectAllPickerSources">
            全选
          </button>
          <button type="button" class="text-button" @click="clearPickerSelection">
            清空
          </button>
        </div>
      </div>

      <div class="picker-source-grid">
        <p v-if="!pagedPickerSources.length">没有符合条件的书源，请调整筛选。</p>
        <button type="button" :aria-pressed="selected.includes(s.id)"
          v-for="s in pagedPickerSources"
          :key="s.id"
          :class="['picker-source-item', { checked: selected.includes(s.id) }]"
          @click="togglePickerSource(s.id)"
        >
          <div class="picker-item-checkbox">
            <CheckSquare v-if="selected.includes(s.id)" :size="16" style="color: var(--accent);" />
            <div v-else class="picker-checkbox-empty"></div>
          </div>
          <div class="picker-item-info">
            <span class="picker-item-name">{{ s.name }}</span>
            <span class="picker-item-url">{{ s.url }}</span>
          </div>
          <span v-if="s.group" class="picker-item-group">{{ s.group }}</span>
        </button>
      </div>

      <div v-if="pickerTotalPages > 1" class="picker-pagination">
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="pickerPage <= 1"
          @click="pickerPage--"
        >
          <ChevronLeft :size="14" />
          上一页
        </button>
        <span class="picker-page-text">
          第 {{ pickerPage }} / {{ pickerTotalPages }} 页
        </span>
        <button
          type="button"
          class="secondary pagination-btn"
          :disabled="pickerPage >= pickerTotalPages"
          @click="pickerPage++"
        >
          下一页
          <ChevronRight :size="14" />
        </button>
      </div>

      <div class="modal-actions picker-modal-footer">
        <button type="button" class="button secondary" @click="showPickerModal = false">
          取消
        </button>
        <button type="button" class="button primary" :disabled="!selected.length" @click="confirmPicker">
          应用 (已选 {{ selected.length }})
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.search-history-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  flex-wrap: wrap;
}

.search-history-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--muted);
  flex-shrink: 0;
}

.search-history-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  flex: 1;
  min-width: 0;
}

.history-chip {
  display: inline-flex;
  align-items: center;
  border-radius: 999px;
  border: 1px solid var(--line);
  background: var(--paper);
  max-width: 100%;
  transition: border-color var(--transition-fast);
}

.history-chip:hover {
  border-color: var(--accent);
}

.history-chip-text {
  appearance: none;
  border: none;
  background: transparent;
  color: var(--ink);
  font-size: 12px;
  padding: 3px 6px 3px 10px;
  cursor: pointer;
  min-width: 0;
  display: block;
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.history-chip-del {
  flex-shrink: 0;
  appearance: none;
  border: none;
  background: transparent;
  color: var(--muted);
  padding: 3px 7px 3px 2px;
  display: inline-flex;
  align-items: center;
  cursor: pointer;
}

.history-chip-del:hover {
  color: var(--ink);
}

.history-clear-btn {
  appearance: none;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 12px;
  cursor: pointer;
  padding: 2px 6px;
}

.history-clear-btn:hover {
  color: var(--accent);
}
.search-history-row button {
  box-shadow: none;
  min-height: 36px;
  transform: none;
}
.history-chip-del { min-width: 32px; padding: 4px; }
.search-bar-row .search-input-box,
.search-bar-row .search-main-btn { border-radius: var(--radius-md); }
.search-bar-row .search-main-btn { box-shadow: var(--shadow-subtle); }
.scope-summary-pill { overflow-wrap: anywhere; white-space: normal; }
.scope-header-left { min-width: 0; }
.scope-header-right { flex-shrink: 0; }
.source-scope-presets, .scope-group-select { min-width: 0; max-width: 100%; }
@media (max-width: 768px) {
  .scope-setting-row { align-items: stretch; gap: 8px; }
}
@media (max-width: 480px) {
  .search-bar-row .search-main-btn { padding: 0 12px; }
  .search-bar-row .search-main-btn svg, .search-icon-slot, .scope-header-right span { display: none; }
  .scope-collapse-header, .scope-collapse-body { padding: 12px; }
  .scope-header-left { gap: 6px; }
  .scope-group-select { max-width: 100%; }
  .search-history-pills { order: 1; flex-basis: 100%; }
  .history-clear-btn { margin-left: auto; }
}
.search-panel, .search-hud, .result-card, .search-result-head, .picker-modal, .empty, .error { overflow-wrap: anywhere; }
.search-panel .search-input-box input::placeholder, .muted, .result-card .result-intro, .result-card .nested-latest-chapter,
.search-history-row button, .search-history-label, .search-hud .hud-stat-label, .picker-modal .picker-item-url {
  color: color-mix(in srgb, var(--ink) 40%, var(--muted)); opacity: 1;
}
.search-panel .scope-tab-btn.active, .search-result-head .mode-tab-btn.active, .search-hud .filter-pill.active,
.pagination-bar .pagination-current, .search-panel .search-main-btn.primary, .result-card .primary, .picker-modal .primary {
  background: var(--ink); color: var(--surface); border-color: var(--ink);
}
.result-card :is(.tag, .added-badge, .primary-badge, .exact-match-badge, .latest-chapter-tag),
.search-panel .scope-summary-pill, .search-hud .stream-badge, .picker-modal .picker-source-item.checked {
  color: var(--ink); background: var(--accent-light); border-color: var(--line-strong); max-width: 100%; white-space: normal;
}
.result-card .added-badge { background: var(--surface-hover); border-left: 3px solid var(--success); padding: 4px 8px; }
.search-hud .stream-badge { flex-wrap: wrap; }
.search-hud .stream-progress-fill { background: var(--accent); }
.search-hud .hud-stat-val, .search-hud .stream-badge strong { color: var(--ink) !important; }
.search-hud-header, .search-hud-status, .retry-row, .nested-source-row, .nested-source-actions, .pagination-controls, .picker-batch-actions { flex-wrap: wrap; min-width: 0; }
.retry-row { display: flex; gap: 8px; margin-bottom: 8px; }
.search-hud-status > span, .nested-source-info, .picker-item-info, .result-card-body { min-width: 0; }
.picker-source-grid .picker-source-item { text-align: left; justify-content: flex-start; color: var(--ink); }
.picker-source-grid .picker-item-group { max-width: 35%; white-space: normal; }
.error { background: var(--surface); color: var(--ink); border-left: 4px solid var(--danger); }
:is(button, a, input, select, .stream-source-flow):focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.search-panel button, .result-card :is(button, a), .search-hud button, .picker-modal button, .pagination-bar button, .mode-tab-btn { min-height: 40px; }
.search-panel .history-chip-del, .search-panel .search-clear-btn { min-width: 40px; justify-content: center; }
@media (max-width: 600px) {
  .picker-modal .modal-header, .picker-modal .modal-title-wrap, .picker-modal .picker-toolbar, .picker-modal .picker-pagination, .picker-modal .picker-batch-bar { flex-wrap: wrap; gap: 4px; }
  .picker-modal .picker-source-grid { grid-template-columns: minmax(0,1fr); min-height: 120px; }
  .picker-modal.panel { overflow-y: auto; }
  .search-panel .search-input-box input, .picker-search-input input { font-size: 16px; }
  .search-hud .hud-stat-grid { grid-template-columns: repeat(auto-fit, minmax(92px, 1fr)); }
  .search-hud-status { width: 100%; }
}
@media (prefers-reduced-motion: reduce) {
  .search-pulse-dot, .spin, .skeleton-shimmer, .stream-progress-fill::after { animation: none; }
  .stream-progress-fill { transition: none; }
}
</style>
