<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronUp,
  List,
  Settings2,
  BookmarkPlus,
  Bookmark as BookmarkIcon,
  Save,
  X,
  Trash2,
  LoaderCircle,
  Maximize2,
  Minimize2,
  AlignJustify,
  AlignLeft,
  Check,
  Type,
  Palette,
  Sliders,
  Sparkles,
  Moon,
  Sun,
  Shuffle,
  Columns,
  Scroll,
  Smartphone,
  Search,
  RefreshCw,
  ArrowUpDown,
  LocateFixed,
  Download,
  Headphones,
  Play,
  Pause,
  Square,
  Plus,
  Languages
} from 'lucide-vue-next'
import { api, ApiError, id, message, getExportUrl, streamSearch } from '../api'
import { toTraditional, toSimplified } from '../chinese'
import { formatChapterTitle, formatReaderChapterCounter, normalizeChapterHeading } from '../chapterTitle'
import ChangeSourceModal from './ChangeSourceModal.vue'
import type { Book, Chapter, ChapterContent, Progress, Bookmark, Settings, SearchResult, Source, BookSourceCandidate, PurifyRule, BookCacheStatus } from '../types'
import { settingLimits, settingsError } from '../validation'
import {
  saveBook,
  getBook,
  saveChapters,
  getChapters,
  getChapterContent,
  getCachedChapterIds
} from '../offline'
import { showConfirm } from '../confirm'
import { discard, pending, stage, upload, uploading } from '../progressQueue'
import { capture, anchorTarget, type Anchor } from '../composables/reader/anchor'
import { useChapterWindow } from '../composables/reader/useChapterWindow'
import { dark } from '../appearance'
import { isControl, useReaderFocus } from '../composables/reader/useReaderFocus'

interface ExtendedReaderPrefs {
  theme: string
  fontFamily: string
  fontSize: number
  lineHeight: number
  paraSpacing: number
  width: number
  textAlign: 'justify' | 'left'
  transitionSpeed: 'off' | 'fast' | 'normal' | 'smooth'
  pageMode: 'scroll' | 'slide'
  adaptiveWidth: boolean
  indent?: boolean
  letterSpacing?: number
  wakeLock?: boolean
  chineseMode?: 'original' | 'simplified' | 'traditional'
  followGlobal: boolean
  tapMode: 'standard' | 'left' | 'right' | 'off'
  continuous: boolean
  autoHide: boolean
}

import { useSlowLoad } from '../composables/useSlowLoad'
import { books, session, updateShelf } from '../stores/library'

const props = defineProps<{ userId: string; bookId: string; initialChapter?: string }>()
const path = `/books/${id(props.bookId)}`

// Core data states
const snapshot = books.value.find(item => item.id === props.bookId)
const epoch = session.value
const book = ref<Book | null>(snapshot ? { ...snapshot } : null)
const chapters = ref<Chapter[]>([]), content = ref<ChapterContent | null>(null), bookmarks = ref<Bookmark[]>([])
const loading = ref(true), chapterLoading = ref(false), error = ref(''), notice = ref('')
const slow = useSlowLoad(() => loading.value || chapterLoading.value)
const panel = ref<'toc' | 'settings' | 'bookmarks' | ''>('')
const position = ref(0), version = ref(0), dirty = ref(false), saving = ref(false), conflict = ref(false)
const savedLabel = ref('进度一致'), note = ref(''), bookmarkBusy = ref(false), settingsBusy = ref(false), showAdvancedPrefs = ref(false)
const tocQuery = ref(''), scroller = ref<HTMLElement | null>(null), isFullscreen = ref(false)
const tocReversed = ref(false)
const lastTargetChapterId = ref('')
const showControls = ref(typeof window !== 'undefined' ? window.innerWidth > 768 : true)
const isFromCache = ref(false)

// Slide & Page Mode States
const slidePage = ref(0)
const totalSlidePages = ref(1)
let touchStartX = 0
let touchStartY = 0
let touchStartTime = 0

// Change Source States
const changeSourceOpen = ref(false)
const changeSourceQuery = ref('')
const changeSourceLoading = ref(false)
const changeSourceSubmitting = ref(false)
const changeSourceResults = ref<SearchResult[]>([])
const changeSourceError = ref('')
const changeSourceProgress = ref({ completed: 0, total: 0 })
let changeSourceAbort: AbortController | null = null
const sourcesMap = ref<Record<string, string>>({})
const enabledSourceIds = ref<string[]>([])
const lastDayTheme = ref('sepia')

const currentSourceName = computed(() => {
  if (book.value?.sourceName) return book.value.sourceName
  if (!book.value?.sourceId) return ''
  return sourcesMap.value[book.value.sourceId] || ''
})

function isCurrentSourceItem(item: SearchResult): boolean {
  if (!book.value) return false
  return item.sourceId === book.value.sourceId && (!book.value.url || item.url === book.value.url)
}

// Feature: Real-time Clock, Battery & Screen WakeLock
const cachedChapterIds = ref<Set<string>>(new Set())
const currentTimeStr = ref('')
const batteryLevel = ref('')
let clockTimer: any = null
let wakeLockSentinel: any = null

function updateStatusInfo() {
  const d = new Date()
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  currentTimeStr.value = `${hh}:${mm}`

  if (typeof navigator !== 'undefined' && (navigator as any).getBattery) {
    (navigator as any).getBattery().then((battery: any) => {
      batteryLevel.value = `${Math.round(battery.level * 100)}%`
    }).catch(() => {})
  }
}

async function requestWakeLock() {
  if (typeof navigator !== 'undefined' && 'wakeLock' in navigator && (navigator as any).wakeLock) {
    try {
      wakeLockSentinel = await (navigator as any).wakeLock.request('screen')
    } catch {}
  }
}

function releaseWakeLock() {
  if (wakeLockSentinel) {
    try { wakeLockSentinel.release() } catch {}
    wakeLockSentinel = null
  }
}

async function refreshCachedChapterIds() {
  try {
    const ids = await getCachedChapterIds(props.bookId)
    cachedChapterIds.value = new Set(ids)
  } catch {}
}

// Configurable Reading Parameters
const prefs = reactive<ExtendedReaderPrefs>({
  followGlobal: true,
  tapMode: 'standard',
  continuous: false,
  autoHide: true,
  theme: 'sepia',
  fontFamily: 'wenkai',
  fontSize: 19,
  lineHeight: 1.95,
  paraSpacing: 1.25,
  width: 780,
  textAlign: 'justify',
  transitionSpeed: 'normal',
  pageMode: 'scroll',
  adaptiveWidth: false,
  indent: true,
  letterSpacing: 0.5,
  wakeLock: true,
  chineseMode: 'original'
})

// Themes metadata (7 major-reader inspired eye-care themes)
const themes = [
  { id: 'sepia', name: '暖阳羊皮', bg: '#f4edd9', fg: '#332b21', border: '#e2d3b5', desc: '' },
  { id: 'meadow', name: '竹叶淡绿', bg: '#e7efe5', fg: '#1f3022', border: '#ccdccc', desc: '' },
  { id: 'cream', name: '秋水米白', bg: '#f7f4ee', fg: '#2b2723', border: '#e6dfd1', desc: '' },
  { id: 'light', name: '现代素白', bg: '#f8f9fa', fg: '#1f2429', border: '#e1e4e8', desc: '' },
  { id: 'twilight', name: '暮霭灰蓝', bg: '#222933', fg: '#d8dfe8', border: '#323c4b', desc: '' },
  { id: 'midnight', name: '深邃夜读', bg: '#121316', fg: '#cfd4dc', border: '#252932', desc: '' },
  { id: 'vintage', name: '复古咖啡', bg: '#ebdcc3', fg: '#3b2c1d', border: '#d9c4a5', desc: '' }
]

// Fonts metadata (Popular reader fonts)
const fonts = [
  { id: 'wenkai', name: '霞鹜文楷', family: 'var(--font-wenkai)', sample: '', desc: '' },
  { id: 'serif', name: '思源宋体', family: 'var(--font-serif)', sample: '', desc: '' },
  { id: 'sans', name: '思源黑体', family: 'var(--font-sans)', sample: '', desc: '' },
  { id: 'kaiti', name: '书法楷体', family: 'var(--font-kaiti)', sample: '', desc: '' },
  { id: 'fangsong', name: '典雅仿宋', family: 'var(--font-fangsong)', sample: '', desc: '' }
]

// Animation speed metadata
const speedDurations: Record<string, string> = {
  off: '0.01ms',
  fast: '140ms',
  normal: '240ms',
  smooth: '380ms'
}

const isNightMode = computed(() => prefs.theme === 'midnight' || prefs.theme === 'twilight')
const schemes = [
  { name: '紧凑', fontSize: 17, lineHeight: 1.6, paraSpacing: 0.6, letterSpacing: 0, width: 880 },
  { name: '舒展', fontSize: 20, lineHeight: 1.9, paraSpacing: 1, letterSpacing: 0.5, width: 760 },
  { name: '大字', fontSize: 26, lineHeight: 1.8, paraSpacing: 1, letterSpacing: 1, width: 820 }
]
function applyScheme({fontSize, lineHeight, paraSpacing, letterSpacing, width}: typeof schemes[number]) {
  Object.assign(prefs, {fontSize, lineHeight, paraSpacing, letterSpacing, width, adaptiveWidth: false})
}
const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
const reduced = ref(motionQuery.matches)
const noMotion = computed(() => reduced.value || prefs.transitionSpeed === 'off')
function updateMotion() { reduced.value = motionQuery.matches }

const currentFont = computed(() => {
  const f = fonts.find(item => item.id === prefs.fontFamily)
  return f ? f.family : 'var(--font-wenkai)'
})

const index = computed(() => chapters.value.findIndex(c => c.id === content.value?.id))
function convertText(text: string): string {
  if (!text) return ''
  if (prefs.chineseMode === 'traditional') return toTraditional(text)
  if (prefs.chineseMode === 'simplified') return toSimplified(text)
  return text
}
const currentChapterName = computed(() => {
  const raw = content.value?.title || (index.value >= 0 ? chapters.value[index.value]?.title : '')
  return formatChapterTitle(convertText(raw))
})
const topChapterCounter = computed(() =>
  formatReaderChapterCounter(currentChapterName.value, index.value, chapters.value.length)
)
const toc = computed(() => {
  const term = tocQuery.value.trim().toLowerCase()
  const list = chapters.value.filter(c => String(c.index + 1) === term || c.title.toLowerCase().includes(term) || convertText(c.title).toLowerCase().includes(term))
  return tocReversed.value ? [...list].reverse() : list
})

// Feature: Text Purification Rules
const defaultPurifyRules: PurifyRule[] = [
  { id: 'p1', name: '净化网站广告水印', pattern: '(?:请收藏本站|笔趣阁|最新网址|wap\\.|www\\.).*?(?:\\r?\\n|$)', replacement: '', enabled: true, isRegex: true },
  { id: 'p2', name: '净化章节末尾催更求票', pattern: '（(?:本章未完|继续阅读|求推荐票|求月票|求打赏|加更).*?）', replacement: '', enabled: true, isRegex: true }
]
function loadPurifyRules(): PurifyRule[] {
  if (typeof localStorage === 'undefined') return defaultPurifyRules
  try {
    const raw = localStorage.getItem('reader_purify_rules_v1')
    if (raw) return JSON.parse(raw)
  } catch {}
  return defaultPurifyRules
}
const purifyRules = ref<PurifyRule[]>(loadPurifyRules())
const settingsActiveTab = ref<'prefs' | 'purify'>('prefs')
const newRuleName = ref('')
const newRulePattern = ref('')
const newRuleReplacement = ref('')
const newRuleIsRegex = ref(true)

watch(purifyRules, val => {
  if (typeof localStorage !== 'undefined') {
    try { localStorage.setItem('reader_purify_rules_v1', JSON.stringify(val)) } catch {}
  }
}, { deep: true })

function addPurifyRule() {
  if (!newRulePattern.value.trim()) return
  purifyRules.value.push({
    id: 'pr_' + Date.now(),
    name: newRuleName.value.trim() || '自定义净化规则 ' + (purifyRules.value.length + 1),
    pattern: newRulePattern.value.trim(),
    replacement: newRuleReplacement.value,
    enabled: true,
    isRegex: newRuleIsRegex.value
  })
  newRuleName.value = ''
  newRulePattern.value = ''
  newRuleReplacement.value = ''
}
function removePurifyRule(id: string) {
  purifyRules.value = purifyRules.value.filter(r => r.id !== id)
}
const compiledPurifyRules = computed(() => {
  const out: Array<{ isRegex: boolean; regex?: RegExp; pattern: string; replacement: string }> = []
  for (const rule of purifyRules.value) {
    if (!rule.enabled || !rule.pattern) continue
    if (rule.isRegex) {
      try {
        out.push({ isRegex: true, regex: new RegExp(rule.pattern, 'g'), pattern: rule.pattern, replacement: rule.replacement || '' })
      } catch {}
    } else {
      out.push({ isRegex: false, pattern: rule.pattern, replacement: rule.replacement || '' })
    }
  }
  return out
})

function applyPurify(text: string): string {
  let res = text
  for (const rule of compiledPurifyRules.value) {
    if (rule.isRegex && rule.regex) {
      res = res.replace(rule.regex, rule.replacement)
    } else {
      res = res.replaceAll(rule.pattern, rule.replacement)
    }
  }
  return res.trim()
}

const paragraphs = computed(() => {
  if (!content.value?.content) return []
  const list = content.value.content
    .split(/\r?\n+/)
    .map(p => convertText(applyPurify(p.trim())))
    .filter(p => p.length > 0)
  const heading = normalizeChapterHeading(currentChapterName.value)
  if (list.length > 1 && heading && normalizeChapterHeading(list[0]) === heading) {
    list.shift()
  }
  return list
})

// Feature: Web Speech API Audio Reader (TTS)
const ttsActive = ref(false)
const ttsPlaying = ref(false)
const ttsIndex = ref(0)
const ttsRate = ref(1.0)
let speechUtterance: SpeechSynthesisUtterance | null = null

function initTts() {
  if (!window.speechSynthesis || !window.SpeechSynthesisUtterance) {
    notice.value = '当前浏览器不支持语音朗读 (Web Speech API)'
    setTimeout(() => { notice.value = '' }, 3000)
    return false
  }
  return true
}
function cancelSpeech() {
  if (!speechUtterance) return
  speechUtterance.onend = speechUtterance.onerror = null
  speechUtterance = null
  window.speechSynthesis.cancel()
}
function readHere() {
  if (ttsActive.value) return stopTts()
  startTts(scroller.value ? capture(scroller.value)?.paragraph : 0)
}
function speakCurrentParagraph() {
  if (typeof window === 'undefined' || !('speechSynthesis' in window)) return
  cancelSpeech()
  if (!ttsActive.value || !ttsPlaying.value) return
  if (ttsIndex.value >= paragraphs.value.length) {
    if (index.value < chapters.value.length - 1) {
      notice.value = '本章朗读完毕，正在载入下一章…'
      setTimeout(() => { notice.value = '' }, 2500)
      openChapter(chapters.value[index.value + 1].id, 0, true, true).then(ok => {
        if (!ttsActive.value) return
        if (!ok || !active || !paragraphs.value.length) return stopTts()
        ttsIndex.value = 0
        speakCurrentParagraph()
      })
    } else {
      notice.value = '全书已朗读完毕'
      stopTts()
    }
    return
  }
  const text = paragraphs.value[ttsIndex.value]
  if (!text || !text.trim()) {
    ttsIndex.value++
    speakCurrentParagraph()
    return
  }
  speechUtterance = new SpeechSynthesisUtterance(text)
  const utterance = speechUtterance
  speechUtterance.rate = ttsRate.value
  speechUtterance.lang = 'zh-CN'
  speechUtterance.onend = () => {
    if (speechUtterance !== utterance) return
    if (ttsActive.value && ttsPlaying.value) {
      ttsIndex.value++
      speakCurrentParagraph()
    }
  }
  speechUtterance.onerror = (e) => {
    if (speechUtterance !== utterance) return
    if (e.error !== 'canceled' && e.error !== 'interrupted') {
      ttsPlaying.value = false
      notice.value = '朗读失败，请检查设备语音服务后重试。'
    }
  }
  window.speechSynthesis.speak(speechUtterance)
}
function startTts(fromIndex = 0) {
  if (!initTts()) return
  if (!paragraphs.value.length) return
  ttsActive.value = true
  ttsPlaying.value = true
  ttsIndex.value = Math.max(0, Math.min(fromIndex, paragraphs.value.length - 1))
  speakCurrentParagraph()
}
function pauseTts() {
  cancelSpeech()
  ttsPlaying.value = false
}
function resumeTts() {
  ttsPlaying.value = true
  speakCurrentParagraph()
}
function stopTts() {
  cancelSpeech()
  if (document.activeElement?.closest('.reader-tts-capsule')) scroller.value?.focus({preventScroll: true})
  ttsActive.value = false
  ttsPlaying.value = false
  ttsIndex.value = 0
}
function nextTtsParagraph() {
  if (ttsIndex.value < paragraphs.value.length - 1) {
    ttsIndex.value++
    if (ttsPlaying.value) speakCurrentParagraph()
  }
}
function prevTtsParagraph() {
  if (ttsIndex.value > 0) {
    ttsIndex.value--
    if (ttsPlaying.value) speakCurrentParagraph()
  }
}
function setTtsRate(rate: number) {
  ttsRate.value = rate
  if (ttsPlaying.value) speakCurrentParagraph()
}

// Feature: Batch Offline Chapter Caching
const cacheModalOpen = ref(false)
const { reader, overlay, handleOverlay } = useReaderFocus(scroller, showControls, panel, cacheModalOpen, changeSourceOpen)
const cachingBusy = ref(false)
const cacheProgress = ref<{ total: number; cached: number }>({ total: 0, cached: 0 })

async function openCacheModal() {
  cacheModalOpen.value = true
  try {
    const status = await api<BookCacheStatus>(`${path}/cache/status`)
    cacheProgress.value = {
      total: status.totalChapters || chapters.value.length,
      cached: status.cachedChapters || 0
    }
  } catch {}
}
async function triggerBatchCache(count: number) {
  if (cachingBusy.value) return
  cachingBusy.value = true
  try {
    const curIndex = index.value >= 0 ? index.value : 0
    const res = await api<{ ok: boolean; cached: number; skipped: number; total: number }>(`${path}/cache`, 'POST', {
      fromOrdinal: curIndex,
      count: count === 0 ? chapters.value.length : count
    })
    notice.value = `已成功提交缓存任务，本次缓存 ${res.cached} 章（跳过已存在 ${res.skipped} 章）`
    setTimeout(() => { notice.value = '' }, 4000)
    const status = await api<BookCacheStatus>(`${path}/cache/status`)
    cacheProgress.value = {
      total: status.totalChapters || chapters.value.length,
      cached: status.cachedChapters || 0
    }
  } catch (e) {
    notice.value = `缓存失败：${message(e)}`
    setTimeout(() => { notice.value = '' }, 4000)
  } finally {
    cachingBusy.value = false
  }
}

let timer: ReturnType<typeof setTimeout> | undefined
let restoring = false
let active = true
let savePromise: Promise<boolean> | null = null

// Map frontend rich theme to backend-allowed theme ('light'|'dark'|'sepia')
function mapThemeToBackend(themeId: string): 'light' | 'dark' | 'sepia' {
  if (themeId === 'midnight' || themeId === 'twilight') return 'dark'
  if (themeId === 'light') return 'light'
  return 'sepia'
}

const lastNightTheme = ref('midnight')
const nightPaper = (id: string) => id === 'midnight' || id === 'twilight'
const dayPaper = (id: string) => !nightPaper(id) && themes.some(t => t.id === id)
let localPrefs = false
function syncPaper() {
  if (prefs.followGlobal) prefs.theme = dark.value ? lastNightTheme.value : lastDayTheme.value
}

// Legacy day colors describe paper, not a deliberate opt-out of global night.
try {
  const parsed = JSON.parse(localStorage.getItem('reader_extended_prefs') || 'null')
  if (parsed && typeof parsed === 'object') {
    localPrefs = true
    for (const key of Object.keys(prefs) as (keyof ExtendedReaderPrefs)[]) {
      if (typeof parsed[key] === typeof prefs[key]) Object.assign(prefs, { [key]: parsed[key] })
    }
    if (dayPaper(parsed.lastDayTheme)) lastDayTheme.value = parsed.lastDayTheme
    if (dayPaper(parsed.theme)) lastDayTheme.value = parsed.theme
    if (nightPaper(parsed.lastNightTheme)) lastNightTheme.value = parsed.lastNightTheme
    if (nightPaper(parsed.theme)) {
      lastNightTheme.value = parsed.theme
      if (parsed.followGlobal == null) prefs.followGlobal = false
    } else if (!dayPaper(parsed.theme)) prefs.theme = lastDayTheme.value
  }
} catch {}
syncPaper()
watch([dark, () => prefs.followGlobal], syncPaper, {flush: 'sync'})

function saveLocalPrefs() {
  localPrefs = true
  try {
    const toSave = { ...prefs, lastDayTheme: lastDayTheme.value, lastNightTheme: lastNightTheme.value }
    localStorage.setItem('reader_extended_prefs', JSON.stringify(toSave))
  } catch {}
}
function choosePaper(theme: string) {
  prefs.followGlobal = false
  if (nightPaper(theme)) lastNightTheme.value = theme
  else lastDayTheme.value = theme
  prefs.theme = theme
}
function toggleNightMode() {
  choosePaper(isNightMode.value ? lastDayTheme.value : lastNightTheme.value)
}

function cacheWarning() { notice.value = '本机缓存写入失败，请检查浏览器存储空间。' }
const {request, prefetchNextChapter, invalidate} = useChapterWindow(props.bookId, chapters, cacheWarning)
let navigation = 0
async function load() {
  const start = navigation
  await uploading(props.userId, props.bookId)?.catch(() => {})
  const local = pending(props.userId, props.bookId)
  error.value = ''

  // 1. Instant local hydration: render cached book + chapter immediately without waiting for network
  let hydrated = false
  const [cachedBook, cachedChapters] = await Promise.all([
    getBook(props.bookId),
    getChapters(props.bookId)
  ])
  if (cachedBook && !cachedBook.isPrivate && cachedChapters && cachedChapters.length > 0) {
    if (snapshot?.progress && snapshot.progress.version > (cachedBook.progress?.version ?? 0)) {
      cachedBook.progress = snapshot.progress
    }
    if (local) cachedBook.progress = local
    book.value = cachedBook
    chapters.value = cachedChapters
    version.value = cachedBook.progress?.version || 0
    const localTarget = local?.chapterId || props.initialChapter || cachedBook.progress?.chapterId || cachedChapters[0]?.id
    if (localTarget) {
      const localContent = await getChapterContent(props.bookId, localTarget)
      if (localContent && localContent.content) {
        content.value = {
          id: localContent.chapterId,
          title: localContent.title,
          content: localContent.content,
          format: 'text'
        }
        isFromCache.value = true
        hydrated = true
        chapterLoading.value=false;loading.value=false;await restore(cachedBook.progress?.chapterId === localTarget ? cachedBook.progress.position : 0)
        if (local) savedLabel.value = '已保存到本机，等待同步'
        prefetchNextChapter(localTarget).catch(() => {})
      }
    }
  }
  if (!hydrated) {
    loading.value = true
  }

  // 2. Non-blocking secondary metadata (bookmarks, settings, sources) — never blocks opening the book
  api<Bookmark[]>(`${path}/bookmarks`).then(m => { bookmarks.value = m || [] }).catch(() => {})
  api<Partial<Settings>>('/settings').then(s => {
    if (s && active && !localPrefs) {
      if (s.fontSize) prefs.fontSize = s.fontSize
      if (s.lineHeight) prefs.lineHeight = s.lineHeight
      if (s.width) prefs.width = s.width
      if (s.theme === 'light' || s.theme === 'sepia') {
        lastDayTheme.value = s.theme
        syncPaper()
      }
    }
  }).catch(() => {})
  loadSourcesList()

  // 3. Critical path: fetch book + chapters (book already includes latest progress)
  try {
    const [b, c] = await Promise.all([
      api<Book>(path),
      api<Chapter[]>(`${path}/chapters`)
    ])
    if (!active || start !== navigation || dirty.value || saving.value) return
    book.value = b
    chapters.value = c || []
    const p = local ?? b.progress
    version.value = p?.version || 0
    if (local) b.progress = local
    void saveBook(b).catch(cacheWarning)
    void saveChapters(b.id, chapters.value).catch(cacheWarning)
    const chapter = local?.chapterId || props.initialChapter || p?.chapterId || chapters.value[0]?.id
    if (chapter) {
      const ratio = p?.chapterId === chapter ? p.position : 0
      if (!hydrated || content.value?.id !== chapter) {
        await openChapter(chapter, ratio, false)
      } else if (Math.abs(position.value - ratio) > 0.0001) {
        await restore(ratio)
      }
      if (local && content.value?.id === chapter) resumeSync()
      else if (!local && chapter !== p?.chapterId && content.value?.id === chapter) scheduleSave()
    } else {
      loading.value = false
    }
  } catch (e) {
    if (e instanceof ApiError && e.code === 'VAULT_LOCKED') {
      book.value = null
      content.value = null
      chapters.value = []
      error.value = message(e)
      loading.value = false
    } else if (!hydrated) {
      error.value = `打开书籍失败：${message(e)}`
      loading.value = false
    }
  }
}

async function loadSourcesList() {
  try {
    const srcs = await api<Source[]>('/sources?brief=1')
    if (Array.isArray(srcs)) {
      const map: Record<string, string> = {}
      const ids: string[] = []
      for (const s of srcs) {
        map[s.id] = s.name
        if (s.enabled) ids.push(s.id)
      }
      sourcesMap.value = map
      enabledSourceIds.value = ids
    }
  } catch {}
}

function updateSlidePageMetrics(syncCurrentPage = true) {
  if (!scroller.value || prefs.pageMode !== 'slide') return
  const el = scroller.value
  const visibleWidth = el.clientWidth
  const paper = el.querySelector<HTMLElement>('.reading-paper')
  const style = getComputedStyle(el)
  if (paper && visibleWidth > 0) {
    const height = Math.max(120, Math.floor(el.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom)))
    const inset = prefs.adaptiveWidth ? 20 : Math.max(24, (visibleWidth - prefs.width) / 2)
    paper.style.setProperty('--slide-height', `${height}px`)
    paper.style.setProperty('--slide-inset', `${inset}px`)
  }
  const totalWidth = el.scrollWidth
  if (visibleWidth > 0) {
    totalSlidePages.value = Math.max(1, Math.round(totalWidth / visibleWidth))
    if (syncCurrentPage) {
      slidePage.value = Math.min(totalSlidePages.value - 1, Math.max(0, Math.round(el.scrollLeft / visibleWidth)))
    }
  }
}

let slideAnimating = false
let slideLockTimer: ReturnType<typeof setTimeout> | undefined
let slideSnapTimer: ReturnType<typeof setTimeout> | undefined

let layoutRevision = 0
let anchor: Anchor | undefined
let anchorTimer: ReturnType<typeof setTimeout>
function rememberAnchor() {
  if (scroller.value && !chapterLoading.value) anchor = capture(scroller.value)
}
async function restore(ratio: number, target?: Anchor) {
  const revision = ++layoutRevision
  clearTimeout(anchorTimer)
  if (!target) anchor = undefined
  restoring = true
  clearTimeout(slideLockTimer)
  clearTimeout(slideSnapTimer)
  slideAnimating = false
  position.value = Math.max(0, Math.min(1, ratio))
  await nextTick()
  if (!active || revision !== layoutRevision) return
  if (scroller.value) {
    if (prefs.pageMode === 'slide') {
      scroller.value.scrollTop = 0
      updateSlidePageMetrics(false)
      await nextTick()
      updateSlidePageMetrics(false)
      const targetPage = Math.round(position.value * (totalSlidePages.value - 1))
      scrollToSlidePage((target && anchorTarget(scroller.value, target, true)) ?? targetPage, false)
    } else {
      scroller.value.scrollLeft = 0
      scroller.value.scrollTop = (target && anchorTarget(scroller.value, target, false)) ?? position.value * Math.max(0, scroller.value.scrollHeight - scroller.value.clientHeight)
    }
  }
  const restoredTop = scroller.value?.scrollTop
  requestAnimationFrame(() => {
    if (revision !== layoutRevision || !active) return
    restoring = false
    // A user scroll in the same frame as restoration must not be discarded.
    if (prefs.pageMode === 'scroll' && scroller.value?.scrollTop !== restoredTop) onScroll()
    // Keep the original character through consecutive reflows. The new page
    // may start earlier; only user navigation should replace the anchor.
    if (!target) rememberAnchor()
  })
}

function scrollToSlidePage(page: number, smooth = true) {
  if (!scroller.value) return
  updateSlidePageMetrics(false)
  const p = Math.max(0, Math.min(totalSlidePages.value - 1, page))
  slidePage.value = p
  scroller.value.scrollTop = 0
  const scrollTarget = p * scroller.value.clientWidth
  clearTimeout(slideLockTimer)
  clearTimeout(slideSnapTimer)
  if (smooth && !noMotion.value) {
    slideAnimating = true
    scroller.value.scrollTo({ left: scrollTarget, behavior: 'smooth' })
    slideLockTimer = setTimeout(() => {
      slideAnimating = false
      if (scroller.value && prefs.pageMode === 'slide') {
        scroller.value.scrollLeft = p * scroller.value.clientWidth
      }
    }, 420)
  } else {
    slideAnimating = false
    scroller.value.scrollLeft = scrollTarget
  }
  if (restoring) return
  if (totalSlidePages.value > 1) {
    position.value = p / (totalSlidePages.value - 1)
  } else {
    position.value = 1
  }
  scheduleSave()
}

function scheduleSave() {
  // A late font or viewport event must not rewind an active scroll.
  anchor = undefined
  clearTimeout(anchorTimer)
  anchorTimer = setTimeout(rememberAnchor, slideAnimating ? 450 : 100)
  navigation++
  dirty.value = true
  clearTimeout(timer)
  if (!conflict.value && active) {
    savedLabel.value = '待保存'
    timer = setTimeout(saveProgress, 1400)
  }
}

let chapterRequest = 0
async function openChapter(chapterId: string, ratio = 0, save = true, fromSpeech = false) {
  if (!fromSpeech && ttsActive.value) stopTts()
  const ticket = ++chapterRequest
  navigation++
  invalidate()
  if (save && dirty.value && !(await saveProgress())) return false
  if (ticket !== chapterRequest || !active) return false
  clearTimeout(timer)
  lastTargetChapterId.value = chapterId
  error.value = ''
  chapterLoading.value = true
  try {
    const cached = await getChapterContent(props.bookId, chapterId)
    if (ticket !== chapterRequest || !active) return false
    const next: ChapterContent = cached?.content
      ? { id: chapterId, title: cached.title, content: cached.content, format: 'text' }
      : await request(chapterId)
    if (ticket !== chapterRequest || !active) return false
    content.value = next
    isFromCache.value = !!cached?.content
    panel.value = ''
    chapterLoading.value = false
    loading.value = false
    await restore(ratio)
    if (ticket !== chapterRequest || !active) return false
    if (save) scheduleSave()
    void prefetchNextChapter(chapterId).catch(() => {})
    return true
  } catch (e) {
    if (ticket === chapterRequest) error.value = `加载章节失败：${message(e)}`
    return false
  } finally {
    if (ticket === chapterRequest) chapterLoading.value = loading.value = false
  }
}

async function retryFailedChapter() {
  const targetId = lastTargetChapterId.value || content.value?.id
  if (targetId && chapters.value.length) {
    await openChapter(targetId, targetId === content.value?.id ? position.value : 0, false)
  } else {
    await load()
  }
}

function getScrollPageStep(el: HTMLElement) {
  const linePx = Math.max(24, Math.round(prefs.fontSize * prefs.lineHeight))
  return Math.max(120, el.clientHeight - linePx)
}

function onScroll() {
  if (restoring || slideAnimating || chapterLoading.value || !content.value || !scroller.value) return
  const el = scroller.value
  if (prefs.pageMode === 'slide') {
    if (el.clientWidth > 0) {
      // A scroll event from restoring the same page can arrive after the frame.
      if (anchor && Math.abs(el.scrollLeft - slidePage.value * el.clientWidth) < 1) return
      totalSlidePages.value = Math.max(1, Math.round(el.scrollWidth / el.clientWidth))
      slidePage.value = Math.min(totalSlidePages.value - 1, Math.max(0, Math.round(el.scrollLeft / el.clientWidth)))
      position.value = totalSlidePages.value > 1 ? slidePage.value / (totalSlidePages.value - 1) : 1
      clearTimeout(slideSnapTimer)
      const alignedLeft = slidePage.value * el.clientWidth
      if (Math.abs(el.scrollLeft - alignedLeft) > 2) {
        slideSnapTimer = setTimeout(() => {
          if (scroller.value && prefs.pageMode === 'slide' && !slideAnimating && !restoring) {
            scroller.value.scrollLeft = slidePage.value * scroller.value.clientWidth
          }
        }, 120)
      }
    }
  } else {
    const max = el.scrollHeight - el.clientHeight
    position.value = max > 0 ? Math.min(1, Math.max(0, el.scrollTop / max)) : 1
    if (prefs.autoHide && showControls.value && !overlay.value && el.scrollTop > 60 && !document.activeElement?.closest('.reader-floating-footer,.reader-floating-header')) {
      showControls.value = false
    }
  }
  scheduleSave()
}

function onSliderScrub(e: Event) {
  const target = e.target as HTMLInputElement
  const ratio = parseFloat(target.value) / 100
  if (scroller.value) {
    if (prefs.pageMode === 'slide') {
      updateSlidePageMetrics(false)
      const targetPage = Math.round(ratio * (totalSlidePages.value - 1))
      scrollToSlidePage(targetPage, false)
    } else {
      const max = scroller.value.scrollHeight - scroller.value.clientHeight
      scroller.value.scrollTop = ratio * max
      position.value = ratio
    }
    scheduleSave()
  }
}

// Previous Page / Action (handles edge of chapter -> prev chapter)
async function prevPage() {
  if (chapterLoading.value || saving.value) return
  if (prefs.pageMode === 'slide') {
    if (slidePage.value > 0) {
      scrollToSlidePage(slidePage.value - 1, true)
    } else if (index.value > 0) {
      // At beginning of chapter: navigate to previous chapter's end
      await openChapter(chapters.value[index.value - 1].id, 1)
    }
  } else {
    if (scroller.value) {
      const step = getScrollPageStep(scroller.value)
      if (scroller.value.scrollTop <= 10 && index.value > 0) {
        await openChapter(chapters.value[index.value - 1].id, 1)
      } else {
        scroller.value.scrollBy({ top: -step, behavior: noMotion.value ? 'instant' : 'smooth' })
      }
    }
  }
}

// Next Page / Action (handles edge of chapter -> next chapter: 翻页等于下一章)
function lastLineVisible(el: HTMLElement) {
  const last = el.querySelector('.chapter-paragraph:last-child')
  if (!last) return false
  const footer = el.parentElement?.querySelector('.reader-micro-status')
    ?? el.closest('.reader')?.querySelector('.reader-floating-footer:not(.hidden)')
  const bottom = Math.min(el.getBoundingClientRect().bottom, footer?.getBoundingClientRect().top ?? Infinity)
  return last.getBoundingClientRect().bottom <= bottom
}

async function nextPage() {
  if (chapterLoading.value || saving.value) return
  if (prefs.pageMode === 'slide') {
    if (slidePage.value < totalSlidePages.value - 1) {
      scrollToSlidePage(slidePage.value + 1, true)
    } else if (index.value < chapters.value.length - 1) {
      // Reached bottom / last page: flip page equals NEXT CHAPTER!
      await openChapter(chapters.value[index.value + 1].id, 0)
    }
  } else {
    if (scroller.value) {
      const max = scroller.value.scrollHeight - scroller.value.clientHeight
      const remaining = max - scroller.value.scrollTop
      if (index.value < chapters.value.length - 1 && (remaining <= 2 || lastLineVisible(scroller.value))) {
        await openChapter(chapters.value[index.value + 1].id, 0)
      } else {
        const step = getScrollPageStep(scroller.value)
        scroller.value.scrollBy({ top: step, behavior: noMotion.value ? 'instant' : 'smooth' })
      }
    }
  }
}

// Require a fresh forward gesture at the bottom, never auto-advance after restore or scrubbing.
let lastWheel = 0
function atChapterEnd() {
  const el = scroller.value
  return prefs.continuous && prefs.pageMode === 'scroll' && el && !restoring && !overlay.value && !ttsActive.value && !chapterLoading.value && !error.value && el.scrollHeight - el.clientHeight - el.scrollTop <= 2
}
function onWheel(e: WheelEvent) {
  const fresh = e.timeStamp - lastWheel > 250
  lastWheel = e.timeStamp
  if (fresh && !e.ctrlKey && e.deltaY > 0 && atChapterEnd()) void nextPage()
}
let startedAtEnd = false
// Touch Gestures for Mobile Swipe
function onTouchStart(e: TouchEvent) {
  touchStartTime = 0
  if (e.touches.length !== 1 || isControl(e.target) || overlay.value) return
  startedAtEnd = !!atChapterEnd()
  touchStartX = e.touches[0].clientX
  touchStartY = e.touches[0].clientY
  touchStartTime = Date.now()
}

function onTouchEnd(e: TouchEvent) {
  if (!touchStartTime || e.touches.length || e.changedTouches.length !== 1 || window.getSelection()?.toString().trim()) return
  const deltaX = e.changedTouches[0].clientX - touchStartX
  const deltaY = e.changedTouches[0].clientY - touchStartY
  const duration = Date.now() - touchStartTime
  touchStartTime = 0
  if (startedAtEnd && deltaY < -64 && Math.abs(deltaX) < -deltaY && atChapterEnd()) {
    void nextPage()
    return
  }

  // Horizontal swipe gesture detection
  if (Math.abs(deltaX) > 30 && Math.abs(deltaX) > Math.abs(deltaY) * 1.2 && duration < 1200) {
    if (deltaX < 0) {
      // Swipe left -> Next Page / Next Chapter
      nextPage()
    } else {
      // Swipe right -> Previous Page / Previous Chapter
      prevPage()
    }
  }
}

// Fullscreen Click Area Navigation
function onReaderBodyClick(e: MouseEvent) {
  if (typeof window !== 'undefined' && window.getSelection()?.toString().trim()) {
    return
  }
  if (overlay.value || isControl(e.target)) return
  const box = scroller.value!.getBoundingClientRect()
  const x = (e.clientX - box.left) / box.width
  const y = (e.clientY - box.top) / box.height
  if (prefs.tapMode === 'standard' && (x < 0.28 || x > 0.72)) {
    return x < 0.28 ? prevPage() : nextPage()
  }
  if ((prefs.tapMode === 'left' && x < 0.38) || (prefs.tapMode === 'right' && x > 0.62)) {
    return y < 0.36 ? prevPage() : nextPage()
  }
  showControls.value = !showControls.value
}

// Change Source Logic (delegated to shared ChangeSourceModal)
function closeChangeSourceModal() {
  changeSourceOpen.value = false
}

async function openChangeSourceModal() {
  if (dirty.value && !(await saveProgress())) return
  if (pending(props.userId, props.bookId)) { error.value = '请先联网同步阅读进度再换源。'; return }
  changeSourceOpen.value = true
}

async function onSourceChanged(payload: { sourceName: string; currentChapterId?: string }) {
  notice.value = `已切换至「${payload.sourceName}」`
  changeSourceOpen.value = false
  setTimeout(() => { notice.value = '' }, 3500)
  const [b, c] = await Promise.all([
    api<Book>(path),
    api<Chapter[]>(`${path}/chapters`)
  ])
  book.value = b
  chapters.value = c || []
  version.value = b.progress?.version ?? 0
  void saveBook(b).catch(cacheWarning)
  void saveChapters(b.id, chapters.value).catch(cacheWarning)
  const target = b.progress?.chapterId || payload.currentChapterId || c[0]?.id
  if (target) await openChapter(target, b.progress?.position ?? 0, false)
}

async function saveProgress(): Promise<boolean> {
  if (savePromise) {
    if (!(await savePromise)) return false
    return dirty.value && !conflict.value ? saveProgress() : !conflict.value
  }
  if (!content.value || !dirty.value) return true
  if (conflict.value) return false
  clearTimeout(timer)
  const snapshot = { chapterId: content.value.id, position: position.value, version: version.value }
  const chapter = chapters.value[index.value]
  const stored = stage(props.userId, props.bookId, snapshot)
  saving.value = true
  savePromise = (async () => {
    try {
      const saved = await upload(props.userId, props.bookId, snapshot)
      version.value = saved.version
      dirty.value = content.value?.id !== snapshot.chapterId || Math.abs(position.value - snapshot.position) > 0.0001
      savedLabel.value = dirty.value ? '待同步' : '已同步到云端'
      if (book.value) {
        book.value.progress = {
          chapterId: snapshot.chapterId,
          chapterIndex: chapter?.index,
          chapterTitle: chapter?.title,
          position: snapshot.position,
          version: saved.version
        }
        if (books.value.some(item => item.id === props.bookId)) updateShelf(epoch, props.bookId, { ...book.value })
        void saveBook(book.value).catch(cacheWarning)
      }
      return true
    } catch (e) {
      if (e instanceof ApiError && e.status===409) {
        conflict.value = true
        error.value = '另一设备已更新阅读进度。请选择要保留的位置。'
        savedLabel.value = '同步冲突'
        return false
      } else {
        if (stored && e instanceof ApiError && e.status === 0) {
          dirty.value = content.value?.id !== snapshot.chapterId || Math.abs(position.value - snapshot.position) > 0.0001
          savedLabel.value = dirty.value ? '待保存' : '已保存到本机，联网后自动同步'
          if (book.value) {
            book.value.progress = snapshot
            void saveBook(book.value).catch(cacheWarning)
          }
          return true
        }
        error.value = stored ? message(e) : '云端与本机保存均失败，请检查网络和存储空间。'
        savedLabel.value = '同步失败，可重试'
        return false
      }
    } finally {
      saving.value = false
      savePromise = null
    }
  })()
  return savePromise
}

async function resolveConflict(keepLocal: boolean) {
  try {
    const remote = await api<Progress>(`${path}/progress`)
    if (!keepLocal) {
      const target = remote.chapterId || chapters.value[0]?.id
      if (!target || !(await openChapter(target, remote.position || 0, false))) return
      discard(props.userId, props.bookId)
    }
    version.value = remote.version
    conflict.value = false
    error.value = ''
    if (keepLocal) {
      dirty.value = true
      await saveProgress()
    } else {
      dirty.value = false
      if (book.value) {
        book.value.progress = remote
        void saveBook(book.value).catch(cacheWarning)
      }
      savedLabel.value = '已使用云端位置'
    }
  } catch (e) {
    error.value = message(e)
  }
}

async function canLeave() {
  clearTimeout(timer)
  if (!dirty.value) return true
  const saved = await saveProgress()
  if (saved && dirty.value) return saveProgress()
  if (!saved) {
    const abandon = await showConfirm({
      title: '未保存的阅读进度',
      message: '阅读进度尚未保存。确定放弃本次未保存的位置并离开吗？',
      confirmText: '放弃离开',
      cancelText: '留在本页',
      danger: true
    })
    if (abandon) {
      discard(props.userId, props.bookId)
      dirty.value = false
    }
    return abandon
  }
  return true
}

function resumeSync() {
  if (!active || !content.value || conflict.value || saving.value) return
  if (dirty.value || pending(props.userId, props.bookId)) {
    dirty.value = true
    void saveProgress()
  }
}
function checkpoint() {
  if (!content.value || !dirty.value || conflict.value) return
  stage(props.userId, props.bookId, { chapterId: content.value.id, position: position.value, version: version.value })
  if (!saving.value) void saveProgress()
}
function visibilityChanged() {
  if (document.hidden) checkpoint()
  else if (navigator.onLine) resumeSync()
}

function beforeUnload(e: BeforeUnloadEvent) {
  if (dirty.value) {
    e.preventDefault()
    e.returnValue = ''
  }
}

async function addBookmark() {
  if (!content.value) return
  bookmarkBusy.value = true
  error.value = ''
  try {
    await api(`${path}/bookmarks`, 'POST', {
      chapterId: content.value.id,
      position: position.value,
      note: note.value.trim()
    })
    bookmarks.value = (await api<Bookmark[]>(`${path}/bookmarks`)) || []
    note.value = ''
    notice.value = '书签已保存。'
    setTimeout(() => { notice.value = '' }, 2500)
  } catch (e) {
    error.value = message(e)
  } finally {
    bookmarkBusy.value = false
  }
}

async function removeBookmark(mark: Bookmark) {
  bookmarkBusy.value = true
  error.value = ''
  try {
    await api(`/bookmarks/${id(mark.id)}`, 'DELETE')
    bookmarks.value = bookmarks.value.filter(b => b.id !== mark.id)
    notice.value = '书签已删除。'
    setTimeout(() => { notice.value = '' }, 2500)
  } catch (e) {
    error.value = message(e)
  } finally {
    bookmarkBusy.value = false
  }
}

async function saveSettings() {
  const backendPayload = {
    theme: mapThemeToBackend(prefs.theme),
    fontSize: prefs.fontSize,
    lineHeight: prefs.lineHeight,
    fontFamily: prefs.fontFamily,
    width: prefs.width
  }
  const err = settingsError(backendPayload)
  if (err) {
    error.value = err
    return
  }
  settingsBusy.value = true
  saveLocalPrefs()
  try {
    await api('/settings', 'PUT', backendPayload)
    notice.value = '阅读偏好已保存并同步。'
    setTimeout(() => { notice.value = '' }, 2500)
  } catch (e) {
    error.value = message(e)
  } finally {
    settingsBusy.value = false
  }
}

async function scrollToActiveTocItem() {
  tocQuery.value = ''
  await nextTick()
  const activeBtn = document.querySelector('.reader-toc button.selected') as HTMLElement | null
  activeBtn?.scrollIntoView({ behavior: noMotion.value ? 'instant' : 'smooth', block: 'center' })
}

function toggle(value: 'toc' | 'settings' | 'bookmarks') {
  panel.value = panel.value === value ? '' : value
  if (panel.value) {
    showControls.value = true
    if (panel.value === 'toc') {
      void refreshCachedChapterIds()
      void scrollToActiveTocItem()
    }
  }
}

function toggleFullscreen() {
  if (!document.fullscreenElement) {
    document.documentElement.requestFullscreen().then(() => (isFullscreen.value = true)).catch(() => {})
  } else {
    document.exitFullscreen().then(() => (isFullscreen.value = false)).catch(() => {})
  }
}

function keydown(e: KeyboardEvent) {
  if (handleOverlay(e) || isControl(e.target) || !content.value || loading.value) return
  if (e.target !== document.body && e.target !== scroller.value && e.target !== document.documentElement) return
  if (window.getSelection()?.toString().trim()) return
  if (e.key === 'ArrowLeft' || e.key === 'PageUp' || (prefs.pageMode === 'slide' && e.key === 'ArrowUp')) {
    e.preventDefault()
    prevPage()
  } else if (e.key === 'ArrowRight' || e.key === 'PageDown' || (prefs.pageMode === 'slide' && e.key === 'ArrowDown')) {
    e.preventDefault()
    nextPage()
  } else if (e.key === ' ') {
    e.preventDefault()
    if (e.shiftKey) prevPage()
    else nextPage()
  }
}

function adjustFontSize(delta: number) {
  prefs.fontSize = Math.min(settingLimits.fontSize.max, Math.max(settingLimits.fontSize.min, prefs.fontSize + delta))
  saveLocalPrefs()
}

function adjustLineHeight(delta: number) {
  const next = Math.round((prefs.lineHeight + delta) * 10) / 10
  prefs.lineHeight = Math.min(settingLimits.lineHeight.max, Math.max(settingLimits.lineHeight.min, next))
  saveLocalPrefs()
}

function adjustParaSpacing(delta: number) {
  const next = Math.round((prefs.paraSpacing + delta) * 10) / 10
  prefs.paraSpacing = Math.min(2.4, Math.max(0.4, next))
  saveLocalPrefs()
}

function adjustLetterSpacing(delta: number) {
  const next = Math.round(((prefs.letterSpacing || 0) + delta) * 10) / 10
  prefs.letterSpacing = Math.min(3, Math.max(0, next))
  saveLocalPrefs()
}

watch(
  () => [prefs.fontSize, prefs.lineHeight, prefs.paraSpacing, prefs.fontFamily, prefs.width, prefs.textAlign, prefs.pageMode, prefs.adaptiveWidth, prefs.indent, prefs.letterSpacing, prefs.wakeLock, prefs.chineseMode],
  () => {
    saveLocalPrefs()
    if (content.value && !chapterLoading.value) void restore(position.value, anchor)
  }
)

watch(
  () => props.initialChapter,
  (nextChapter) => {
    if (nextChapter && nextChapter !== content.value?.id && !loading.value) {
      void openChapter(nextChapter)
    }
  }
)

watch(
  () => [prefs.theme, prefs.followGlobal, prefs.tapMode, prefs.continuous, prefs.autoHide, prefs.transitionSpeed],
  () => {
    saveLocalPrefs()
  }
)

let readingResizeObserver: ResizeObserver | undefined
function handleResize() {
  if (content.value && !chapterLoading.value && !restoring) void restore(position.value, anchor)
}

function onFullscreenChange() {
  isFullscreen.value = !!document.fullscreenElement
}

onMounted(() => {
  motionQuery.addEventListener?.('change', updateMotion)
  load()
  updateStatusInfo()
  clockTimer = setInterval(updateStatusInfo, 30000)
  if (prefs.wakeLock) void requestWakeLock()
  void refreshCachedChapterIds()
  window.addEventListener('beforeunload', beforeUnload)
  window.addEventListener('pagehide', checkpoint)
  window.addEventListener('online', resumeSync)
  window.addEventListener('offline', checkpoint)
  document.addEventListener('visibilitychange', visibilityChanged)
  window.addEventListener('keydown', keydown)
  window.addEventListener('resize', handleResize)
  readingResizeObserver = new ResizeObserver(handleResize)
  if (scroller.value) readingResizeObserver.observe(scroller.value)
  document.fonts?.addEventListener('loadingdone', handleResize)
  document.addEventListener('fullscreenchange', onFullscreenChange)
})

onUnmounted(() => {
  motionQuery.removeEventListener?.('change', updateMotion)
  active = false
  clearTimeout(anchorTimer)
  invalidate()
  window.removeEventListener('pagehide', checkpoint)
  window.removeEventListener('online', resumeSync)
  window.removeEventListener('offline', checkpoint)
  document.removeEventListener('visibilitychange', visibilityChanged)
  clearTimeout(timer)
  clearTimeout(slideLockTimer)
  clearTimeout(slideSnapTimer)
  stopTts()
  clearInterval(clockTimer)
  releaseWakeLock()
  window.removeEventListener('beforeunload', beforeUnload)
  window.removeEventListener('keydown', keydown)
  window.removeEventListener('resize', handleResize)
  readingResizeObserver?.disconnect()
  document.fonts?.removeEventListener('loadingdone', handleResize)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
})

defineExpose({canLeave})
</script>

<template>
  <div
    ref="reader"
    :data-motion="noMotion ? 'off' : 'on'"
    :data-controls="showControls"
    :class="['reader', `theme-${prefs.theme}`, { 'is-night': isNightMode, 'adaptive-mode': prefs.adaptiveWidth }]"
    :style="{
      '--reader-para-spacing': `${prefs.paraSpacing}em`,
      '--reader-align': prefs.textAlign,
      '--reader-indent': prefs.indent ? '2em' : '0',
      '--reader-letter-spacing': `${prefs.letterSpacing || 0}px`,
      '--reader-duration': speedDurations[prefs.transitionSpeed] || '240ms'
    }"
  >
    <!-- Top Floating Capsule Header -->
    <header class="reader-floating-header" :class="{ hidden: !showControls || overlay }" :inert="!showControls || !!overlay">
      <div class="reader-header-left">
        <a class="reader-header-back" href="#/library" title="返回书架">
          <ArrowLeft :size="16" />
          <span>书架</span>
        </a>
      </div>

      <div class="reader-header-title">
        <strong>{{ book?.title || '阅读' }}</strong>
        <span class="reader-header-sub">
          <span class="reader-header-chapter">{{ currentChapterName || '正在载入书页…' }}</span>
          <span v-if="isFromCache" class="offline-badge" style="font-size: 10px; padding: 1px 6px;">离线已缓存</span>
        </span>
      </div>

      <div class="reader-header-tools">
        <!-- Change Source Quick Action (Desktop) -->
        <button
          v-if="book?.kind === 'online'"
          class="tool-btn-highlight desktop-only"
          :class="{ selected: changeSourceOpen }"
          @click="openChangeSourceModal"
          aria-label="一键换源"
          title="换源"
        >
          <Shuffle :size="16" />
          <span class="tool-label">换源</span>
        </button>

        <!-- Quick Day / Night Toggle (Desktop) -->
        <button
          class="desktop-only"
          @click="toggleNightMode"
          :aria-label="isNightMode ? '切换到日间模式' : '切换到夜间护眼模式'"
          :title="isNightMode ? '日间模式' : '夜间模式'"
        >
          <Sun v-if="isNightMode" :size="17" />
          <Moon v-else :size="17" />
        </button>

        <!-- TOC Button (Desktop) -->
        <button
          class="desktop-only"
          :class="{ selected: panel === 'toc' }"
          :aria-expanded="panel === 'toc'"
          @click="toggle('toc')"
          aria-label="章节目录"
          title="章节目录"
        >
          <List :size="18" />
        </button>
        <!-- Bookmarks Button -->
        <button
          :class="{ selected: panel === 'bookmarks' }"
          :aria-expanded="panel === 'bookmarks'"
          @click="toggle('bookmarks')"
          aria-label="书签"
          title="书签"
        >
          <BookmarkIcon :size="18" />
        </button>
        <!-- Batch Offline Cache Button (Desktop) -->
        <button
          class="desktop-only"
          :class="{ selected: cacheModalOpen }"
          @click="openCacheModal"
          aria-label="离线缓存"
          title="离线缓存"
        >
          <Download :size="17" />
        </button>

        <!-- TTS Audio Player Button (Desktop) -->
        <button
          class="desktop-only"
          :class="{ selected: ttsActive }"
          @click="readHere" :disabled="!paragraphs.length || chapterLoading" :aria-pressed="ttsActive"
          aria-label="听书朗读"
          title="听书"
        >
          <Headphones :size="17" />
        </button>

        <!-- Export Book TXT Button (Desktop) -->
        <a
          class="reader-header-icon-link desktop-only"
          :href="getExportUrl(props.bookId)"
          target="_blank"
          aria-label="导出TXT"
          title="导出TXT"
        >
          <Download :size="17" />
        </a>

        <!-- Settings Button -->
        <button
          :class="{ selected: panel === 'settings' }"
          :aria-expanded="panel === 'settings'"
          @click="toggle('settings')"
          aria-label="阅读偏好设置"
          title="设置"
        >
          <Settings2 :size="18" />
        </button>

        <!-- Fullscreen Button -->
        <button
          @click="toggleFullscreen"
          :aria-label="isFullscreen ? '退出全屏' : '全屏'"
          :title="isFullscreen ? '退出全屏' : '全屏'"
        >
          <Minimize2 v-if="isFullscreen" :size="17" />
          <Maximize2 v-else :size="17" />
        </button>
      </div>
    </header>

    <!-- Notification Banners -->
    <div v-if="error" class="error reader-message" role="alert" style="margin: 70px 24px 0; z-index: 45;">
      <span>{{ error }}</span>
      <div v-if="conflict" class="actions">
        <button @click="resolveConflict(false)" :disabled="saving">使用云端位置</button>
        <button @click="resolveConflict(true)" :disabled="saving">保留当前位置并覆盖</button>
      </div>
      <div v-else class="actions">
        <button v-if="book?.kind === 'online'" class="text-button" @click="openChangeSourceModal">
          <Shuffle :size="15" /> 一键换源
        </button>
        <button class="text-button" @click="retryFailedChapter">
          <RefreshCw :size="14" /> 重试加载
        </button>
        <button class="icon-button" @click="error = ''" aria-label="关闭错误提示"><X :size="15" /></button>
      </div>
    </div>
    <div v-if="notice" class="success reader-message" role="status" style="margin: 70px 24px 0; z-index: 45;">
      {{ notice }}
      <button class="icon-button" @click="notice = ''" aria-label="关闭提示"><X :size="15" /></button>
    </div>

    <!-- Main Reading Body Canvas with Touch Gestures & 3-Area Click -->
    <div
      class="reader-body"
      :aria-busy="loading || chapterLoading"
    >
      <!-- Backdrop for Drawers -->
      <div v-if="panel" class="reader-backdrop" @click="panel = ''"></div>

      <!-- Rounded Slide-In Drawer Panels (Native Bottom Sheet on Mobile) -->
      <aside v-if="panel" class="reader-drawer" role="dialog" aria-modal="true" tabindex="-1" :class="{ 'is-toc': panel === 'toc' }" :aria-label="panel === 'toc' ? '章节目录' : panel === 'settings' ? '阅读设置' : '我的书签'">
        <div class="drawer-drag-bar" aria-hidden="true" @click="panel = ''"></div>
        <div class="drawer-header">
          <h2>{{ panel === 'toc' ? '目录' : panel === 'settings' ? '设置' : '书签' }}</h2>
          <button class="icon-button" @click="panel = ''" aria-label="关闭面板"><X :size="18" /></button>
        </div>
        <div class="drawer-body">
          <!-- 1. TOC Panel -->
          <template v-if="panel === 'toc'">
            <div class="reader-toc-toolbar">
              <input v-model="tocQuery" type="search" placeholder="搜索章节名称或序号…" aria-label="搜索章节" />
              <div class="reader-toc-actions">
                <button
                  type="button"
                  class="secondary compact-btn"
                  @click="scrollToActiveTocItem"
                  title="定位当前阅读章节"
                >
                  <LocateFixed :size="14" />
                  <span>当前章</span>
                </button>
                <button
                  type="button"
                  class="secondary compact-btn"
                  @click="tocReversed = !tocReversed"
                  :title="tocReversed ? '切换为正序' : '切换为倒序'"
                >
                  <ArrowUpDown :size="14" />
                  <span>{{ tocReversed ? '倒序' : '正序' }}</span>
                </button>
              </div>
            </div>
            <div class="reader-toc">
              <button
                v-for="chapter in toc"
                :key="chapter.id"
                :class="{ selected: content?.id === chapter.id }"
                :aria-current="content?.id === chapter.id ? 'true' : undefined"
                :disabled="chapterLoading || saving"
                @click="openChapter(chapter.id)"
              >
                <small>{{ chapter.index + 1 }}</small>
                <span>{{ formatChapterTitle(convertText(chapter.title)) }}</span>
                <span v-if="cachedChapterIds.has(chapter.id)" class="toc-cached-badge">已缓存</span>
                <Check v-if="content?.id === chapter.id" :size="14" style="margin-left: auto;" />
              </button>
              <p v-if="!toc.length" class="muted" style="text-align: center; padding: 20px 0;">未找到匹配章节</p>
            </div>
          </template>

          <!-- 2. Settings Panel -->
          <div v-else-if="panel === 'settings'" class="form-stack">
            <!-- Tabs: Preferences vs Purification Rules -->
            <div class="settings-tab-bar">
              <button
                type="button"
                :class="['tab-btn', { active: settingsActiveTab === 'prefs' }]"
                :aria-pressed="settingsActiveTab === 'prefs'"
                @click="settingsActiveTab = 'prefs'"
              >
                排版与操作
              </button>
              <button
                type="button"
                :class="['tab-btn', { active: settingsActiveTab === 'purify' }]"
                :aria-pressed="settingsActiveTab === 'purify'"
                @click="settingsActiveTab = 'purify'"
              >
                净化规则 ({{ purifyRules.filter(r => r.enabled).length }}/{{ purifyRules.length }})
              </button>
            </div>

            <!-- Tab 1: Prefs -->
            <form v-if="settingsActiveTab === 'prefs'" class="form-stack" @submit.prevent="saveSettings">
              <!-- Quick Actions Bar -->
              <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 8px;">
                <button
                  type="button"
                  class="button secondary"
                  @click="panel = ''; readHere()" :disabled="!paragraphs.length || chapterLoading"
                >
                  <Headphones :size="15" />
                  <span>{{ ttsActive ? '关闭听书' : '从此处听' }}</span>
                </button>
                <button
                  type="button"
                  class="button secondary"
                  @click="panel = ''; openCacheModal()"
                >
                  <Download :size="15" />
                  <span>离线缓存</span>
                </button>
              </div>
            <!-- 排版实时预览卡片 (UI改造 U06) -->
            <div
              class="reader-prefs-preview"
              :class="`theme-${prefs.theme}`"
              :style="{
                fontFamily: currentFont,
                fontSize: `${Math.min(Math.max(prefs.fontSize, 15), 22)}px`,
                lineHeight: prefs.lineHeight,
                letterSpacing: `${prefs.letterSpacing || 0}px`,
                textAlign: prefs.textAlign
              }"
            >
              <div class="preview-header">
                <Sparkles :size="12" />
                <span>排版实时预览</span>
              </div>
              <p>{{ paragraphs[anchor?.paragraph ?? 0]?.slice(0, 36) || '山间一夜雨，树杪百重泉。' }}</p>
            </div>
            <div class="reader-schemes" role="group" aria-label="阅读方案">
              <button type="button" v-for="s in schemes" :key="s.name" @click="applyScheme(s)"
                :aria-pressed="!prefs.adaptiveWidth && s.fontSize === prefs.fontSize && s.lineHeight === prefs.lineHeight && s.width === prefs.width && s.letterSpacing === prefs.letterSpacing && s.paraSpacing === prefs.paraSpacing">
                {{ s.name }} · {{ s.fontSize }}
              </button>
            </div>

            <!-- 第一层：高频排版核心调节 (常驻) -->
            <!-- Font Size -->
            <div class="setting-row">
              <div class="setting-header">
                <span>字号</span>
                <div class="setting-stepper">
                  <button type="button" class="stepper-btn" aria-label="减小字号" @click="adjustFontSize(-1)">−</button>
                  <span style="font-weight: 600; min-width: 48px; text-align: center;">{{ prefs.fontSize }}px</span>
                  <button type="button" class="stepper-btn" aria-label="增大字号" @click="adjustFontSize(1)">+</button>
                </div>
              </div>
              <input v-model.number="prefs.fontSize" type="range" aria-label="字号" :aria-valuetext="`${prefs.fontSize} 像素`" :min="settingLimits.fontSize.min" :max="settingLimits.fontSize.max" step="1" />
            </div>

            <!-- Line Height -->
            <div class="setting-row">
              <div class="setting-header">
                <span>行距</span>
                <div class="setting-stepper">
                  <button type="button" class="stepper-btn" aria-label="减小行高" @click="adjustLineHeight(-0.1)">−</button>
                  <span style="font-weight: 600; min-width: 48px; text-align: center;">{{ prefs.lineHeight }}x</span>
                  <button type="button" class="stepper-btn" aria-label="增大行高" @click="adjustLineHeight(0.1)">+</button>
                </div>
              </div>
              <input v-model.number="prefs.lineHeight" type="range" aria-label="行高" :aria-valuetext="`${prefs.lineHeight} 倍`" :min="settingLimits.lineHeight.min" :max="settingLimits.lineHeight.max" step="0.1" />
            </div>

            <!-- Page Navigation Mode Selection -->
            <div class="settings-section-title">
              <Columns :size="13" style="display: inline; margin-right: 4px;" />
              翻页方式
            </div>
            <div class="mode-selector-grid">
              <button
                type="button"
                :class="['mode-tab-btn', { active: prefs.pageMode === 'slide' }]"
                @click="prefs.pageMode = 'slide'"
                :aria-pressed="prefs.pageMode === 'slide'"
              >
                <Columns :size="16" />
                <div class="mode-text">
                  <strong>左右滑动</strong>
                  
                </div>
              </button>
              <button
                type="button"
                :class="['mode-tab-btn', { active: prefs.pageMode === 'scroll' }]"
                @click="prefs.pageMode = 'scroll'"
                :aria-pressed="prefs.pageMode === 'scroll'"
              >
                <Scroll :size="16" />
                <div class="mode-text">
                  <strong>上下滚动</strong>
                  
                </div>
              </button>
            </div>

            <label class="reader-option">点击翻页
              <select v-model="prefs.tapMode">
                <option value="standard">左右两侧</option><option value="left">左手单侧</option>
                <option value="right">右手单侧</option><option value="off">关闭</option>
              </select>
            </label>
            <small class="muted">{{ prefs.tapMode === 'standard' ? '左侧上一页，右侧下一页。' : prefs.tapMode === 'off' ? '点击仅切换工具栏。' : '单手侧上方上一页，下方下一页。' }} 点中央或按 Esc 切换工具栏。</small>
            <label class="reader-option" v-if="prefs.pageMode === 'scroll'">连续阅读 · 章末再上滑进入下一章<input type="checkbox" v-model="prefs.continuous" /></label>
            <label class="reader-option">滚动时自动隐藏工具栏<input type="checkbox" v-model="prefs.autoHide" /></label>
            <!-- Theme Color Swatches -->
            <div class="settings-section-title">
              <Palette :size="13" style="display: inline; margin-right: 4px;" />
              背景
            </div>
            <label class="reader-option">跟随全局明暗<input type="checkbox" v-model="prefs.followGlobal" /></label>
            <div class="theme-swatches">
              <button type="button" :aria-pressed="prefs.theme === t.id"
                v-for="t in themes"
                :key="t.id"
                :class="['theme-swatch', { selected: prefs.theme === t.id }]"
                @click="choosePaper(t.id)"
                :title="t.desc"
              >
                <div class="swatch-circle" :style="{ background: t.bg, borderColor: t.border }"></div>
                <span>{{ t.name }}</span>
              </button>
            </div>

            <!-- 第二层：字体选择与简繁转换 -->
            <div class="settings-section-title">
              <Type :size="13" style="display: inline; margin-right: 4px;" />
              字体
            </div>
            <div class="font-picker">
              <button type="button" :aria-pressed="prefs.fontFamily === f.id"
                v-for="f in fonts"
                :key="f.id"
                :class="['font-option', { selected: prefs.fontFamily === f.id }]"
                :style="{ fontFamily: f.family }"
                @click="prefs.fontFamily = f.id"
                :title="f.desc"
              >
                <strong>{{ f.name }}</strong>
                
              </button>
            </div>

            <!-- Chinese Simplified / Traditional Switch -->
            <div class="settings-section-title">
              <Languages :size="13" style="display: inline; margin-right: 4px;" />
              简繁转换
            </div>
            <div class="mode-selector-grid" style="grid-template-columns: repeat(3, 1fr);">
              <button
                type="button"
                :class="['mode-tab-btn', { active: !prefs.chineseMode || prefs.chineseMode === 'original' }]"
                @click="prefs.chineseMode = 'original'; saveLocalPrefs()"
              >
                <div class="mode-text">
                  <strong>原文</strong>
                  
                </div>
              </button>
              <button
                type="button"
                :class="['mode-tab-btn', { active: prefs.chineseMode === 'simplified' }]"
                @click="prefs.chineseMode = 'simplified'; saveLocalPrefs()"
              >
                <div class="mode-text">
                  <strong>简体</strong>
                  
                </div>
              </button>
              <button
                type="button"
                :class="['mode-tab-btn', { active: prefs.chineseMode === 'traditional' }]"
                @click="prefs.chineseMode = 'traditional'; saveLocalPrefs()"
              >
                <div class="mode-text">
                  <strong>繁体</strong>
                  
                </div>
              </button>
            </div>

            <!-- 高级排版面板 -->
            <button
              type="button"
              class="advanced-prefs-toggle"
              :class="{ open: showAdvancedPrefs }"
              @click="showAdvancedPrefs = !showAdvancedPrefs"
              :aria-expanded="showAdvancedPrefs"
            >
              <div class="toggle-title">
                <Sliders :size="14" />
                <span>高级排版</span>
              </div>
              <ChevronUp v-if="showAdvancedPrefs" :size="15" />
              <ChevronDown v-else :size="15" />
            </button>

            <div v-show="showAdvancedPrefs" class="advanced-prefs-body">
              <!-- Paragraph Spacing -->
              <div class="setting-row">
                <div class="setting-header">
                  <span>段落间距</span>
                  <div class="setting-stepper">
                    <button type="button" class="stepper-btn" aria-label="减小段距" @click="adjustParaSpacing(-0.2)">−</button>
                    <span style="font-weight: 600; min-width: 48px; text-align: center;">{{ prefs.paraSpacing }}em</span>
                    <button type="button" class="stepper-btn" aria-label="增大段距" @click="adjustParaSpacing(0.2)">+</button>
                  </div>
                </div>
                <input v-model.number="prefs.paraSpacing" type="range" aria-label="段距" :aria-valuetext="`${prefs.paraSpacing} 倍字号`" min="0.4" max="2.4" step="0.05" />
              </div>

              <!-- Letter Spacing -->
              <div class="setting-row">
                <div class="setting-header">
                  <span>字间微距</span>
                  <div class="setting-stepper">
                    <button type="button" class="stepper-btn" aria-label="减小字距" @click="adjustLetterSpacing(-0.2)">−</button>
                    <span style="font-weight: 600; min-width: 48px; text-align: center;">{{ prefs.letterSpacing || 0 }}px</span>
                    <button type="button" class="stepper-btn" aria-label="增大字距" @click="adjustLetterSpacing(0.2)">+</button>
                  </div>
                </div>
                <input v-model.number="prefs.letterSpacing" type="range" aria-label="字距" :aria-valuetext="`${prefs.letterSpacing} 像素`" min="0" max="3" step="0.1" />
              </div>

              <!-- First Line Indent & WakeLock Toggles -->
              <div class="toggle-option-card" @click="prefs.indent = !prefs.indent">
                <div>
                  <strong>首行缩进</strong>
                </div>
                <input type="checkbox" aria-label="首行缩进" v-model="prefs.indent" @click.stop />
              </div>

              <div class="toggle-option-card" @click="prefs.wakeLock = !prefs.wakeLock; prefs.wakeLock ? requestWakeLock() : releaseWakeLock()">
                <div>
                  <strong>屏幕常亮</strong>
                </div>
                <input type="checkbox" aria-label="屏幕常亮" :checked="prefs.wakeLock" @click.stop="prefs.wakeLock = !prefs.wakeLock; prefs.wakeLock ? requestWakeLock() : releaseWakeLock()" />
              </div>

              <!-- Mobile / Responsive Viewport Mode -->
              <div class="toggle-option-card" @click="prefs.adaptiveWidth = !prefs.adaptiveWidth">
                <div class="toggle-info">
                  <strong>自适应宽度</strong>
                </div>
                <input type="checkbox" aria-label="自适应宽度" v-model="prefs.adaptiveWidth" @click.stop />
              </div>

              <!-- Reading Width -->
              <div v-if="!prefs.adaptiveWidth" class="setting-row">
                <div class="setting-header">
                  <span>版心宽度</span>
                  <span style="font-weight: 600;">{{ prefs.width }}px</span>
                </div>
                <input v-model.number="prefs.width" type="range" aria-label="正文宽度" :aria-valuetext="`${prefs.width} 像素`" :min="settingLimits.width.min" :max="settingLimits.width.max" step="20" />
              </div>

              <!-- Text Alignment -->
              <div class="setting-row">
                <div class="setting-header">
                  <span>排版对齐</span>
                </div>
                <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 8px;">
                  <button
                    type="button"
                    :class="['button', { primary: prefs.textAlign === 'justify' }]"
                    @click="prefs.textAlign = 'justify'"
                  >
                    <AlignJustify :size="15" />
                    两端对齐
                  </button>
                  <button
                    type="button"
                    :class="['button', { primary: prefs.textAlign === 'left' }]"
                    @click="prefs.textAlign = 'left'"
                  >
                    <AlignLeft :size="15" />
                    左对齐
                  </button>
                </div>
              </div>

              <!-- Animation Transition Speed -->
              <div class="setting-row">
                <div class="setting-header">
                  <span>
                    <Sparkles :size="13" style="display: inline; margin-right: 4px;" />
                    翻页动效
                  </span>
                </div>
                <div class="speed-picker">
                  <button type="button" :aria-pressed="prefs.transitionSpeed === s.id"
                    v-for="s in [
                      { id: 'off', label: '关闭', hint: '0ms' },
                      { id: 'fast', label: '快速', hint: '140ms' },
                      { id: 'normal', label: '标准', hint: '240ms' },
                      { id: 'smooth', label: '丝滑', hint: '380ms' }
                    ]"
                    :key="s.id"
                    :class="['speed-option', { selected: prefs.transitionSpeed === s.id }]"
                    @click="prefs.transitionSpeed = (s.id as any)"
                  >
                    <strong>{{ s.label }}</strong>
                    
                  </button>
                </div>
              </div>
            </div>

            <!-- Save Action Button (功能07) -->
            <div style="margin-top: 16px;">
              <button class="primary wide" :disabled="settingsBusy">
                <Save :size="16" />
                {{ settingsBusy ? '保存中…' : '保存设置' }}
              </button>
              
            </div>
            </form>

            <!-- Tab 2: Text Purification Rules -->
            <div v-else class="purify-settings-section">
              

              <!-- Rules List -->
              <div class="purify-rules-list">
                <div v-for="rule in purifyRules" :key="rule.id" class="purify-rule-item">
                  <div style="display: flex; align-items: center; gap: 8px; flex: 1; min-width: 0;">
                    <input
                      type="checkbox"
                      v-model="rule.enabled"
                      :id="`rule-${rule.id}`"
                    />
                    <div style="min-width: 0; flex: 1;">
                      <label :for="`rule-${rule.id}`" style="font-weight: 600; font-size: 13px; display: block; cursor: pointer;">
                        {{ rule.name }}
                      </label>
                      <small class="muted" style="display: block; font-family: var(--font-mono); font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;">
                        {{ rule.isRegex ? '/' + rule.pattern + '/g' : rule.pattern }} → {{ rule.replacement ? rule.replacement : '(空)' }}
                      </small>
                    </div>
                  </div>
                  <button
                    type="button"
                    class="icon-button danger"
                    @click="removePurifyRule(rule.id)"
                    aria-label="删除规则"
                    title="删除规则"
                  >
                    <Trash2 :size="14" />
                  </button>
                </div>
              </div>

              <!-- Add Custom Rule Card -->
              <div class="cache-stat-box" style="margin-top: 16px;">
                <div class="settings-section-title" style="margin-bottom: 8px;">
                  <Plus :size="13" style="display: inline; margin-right: 4px;" />
                  添加自定义净化规则
                </div>
                <div style="display: flex; flex-direction: column; gap: 8px;">
                  <input
                    v-model="newRuleName"
                    placeholder="规则名称（选填）"
                    style="font-size: 13px;"
                  />
                  <input
                    v-model="newRulePattern"
                    placeholder="匹配模式（关键词或正则）*"
                    style="font-size: 13px;"
                  />
                  <input
                    v-model="newRuleReplacement"
                    placeholder="替换内容（选填）"
                    style="font-size: 13px;"
                  />
                  <div style="display: flex; align-items: center; justify-content: space-between; margin-top: 4px;">
                    <label style="display: flex; align-items: center; gap: 6px; font-size: 12px; cursor: pointer;">
                      <input type="checkbox" v-model="newRuleIsRegex" />
                      <span>正则表达式模式</span>
                    </label>
                    <button
                      type="button"
                      class="button primary"
                      style="padding: 4px 14px; font-size: 12px;"
                      :disabled="!newRulePattern.trim()"
                      @click="addPurifyRule"
                    >
                      添加规则
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- 3. Bookmarks Panel -->
          <template v-else>
            <form class="form-stack bookmark-form" @submit.prevent="addBookmark" style="margin-bottom: 24px;">
              <label>
                添加批注
                <textarea v-model="note" rows="2" maxlength="1000" placeholder="写下批注备忘（选填）…" />
              </label>
              <button class="primary wide" :disabled="bookmarkBusy || !content || chapterLoading">
                <BookmarkPlus :size="16" />
                添加当前位置书签 ({{ Math.round(position * 100) }}%)
              </button>
            </form>

            <div v-if="!bookmarks.length" class="empty" style="padding: 24px 0;">
              <BookmarkIcon :size="28" style="opacity: 0.3;" />
              <p class="muted" style="margin-top: 8px;">暂无书签</p>
            </div>

            <article v-for="mark in bookmarks" :key="mark.id" class="bookmark-item">
              <button
                class="bookmark-jump"
                :disabled="chapterLoading || saving"
                @click="panel = ''; openChapter(mark.chapterId, mark.position)"
              >
                <strong>{{ mark.chapterTitle || chapters.find(c => c.id === mark.chapterId)?.title || ('第 ' + mark.chapterId + ' 章') }}</strong>
                <small style="color: var(--accent); font-weight: 600; display: block; margin: 2px 0 4px;">
                  章内 {{ Math.round(mark.position * 100) }}%
                </small>
                <p v-if="mark.note" style="font-size: 13px; color: var(--muted); margin: 0;">{{ mark.note }}</p>
              </button>
              <button
                class="icon-button danger"
                :disabled="bookmarkBusy"
                @click="removeBookmark(mark)"
                aria-label="删除书签"
                title="删除书签"
              >
                <Trash2 :size="15" />
              </button>
            </article>
          </template>
        </div>
      </aside>

      <!-- Change Source Dialog Modal -->
      <ChangeSourceModal
        :open="changeSourceOpen"
        :book="book"
        :current-chapter-title="currentChapterName"
        @close="closeChangeSourceModal"
        @changed="onSourceChanged"
      />

      <!-- Batch Cache Modal -->
      <div v-if="cacheModalOpen" class="modal-backdrop" @click="cacheModalOpen = false">
        <div class="modal-card" role="dialog" aria-modal="true" aria-label="离线缓存" tabindex="-1" style="max-width: 480px;" @click.stop>
          <div class="modal-header">
            <div>
              <h3>离线缓存</h3>
              <p class="muted" style="font-size: 13px; margin-top: 2px;">
                《{{ book?.title }}》
              </p>
            </div>
            <button class="icon-button" @click="cacheModalOpen = false" aria-label="关闭缓存弹窗">
              <X :size="18" />
            </button>
          </div>

          <div class="modal-content" style="padding: 16px 0;">
            <div class="cache-stat-box" style="margin-bottom: 20px;">
              <div style="display: flex; justify-content: space-between; margin-bottom: 8px; font-size: 13px;">
                <span>已缓存进度</span>
                <strong>
                  {{ cacheProgress.cached }} / {{ cacheProgress.total || chapters.length }} 章
                  ({{ Math.round((cacheProgress.cached / Math.max(1, cacheProgress.total || chapters.length)) * 100) }}%)
                </strong>
              </div>
              <div class="progress-bar-track">
                <div
                  class="progress-bar-fill"
                  :style="{ width: `${Math.min(100, Math.round((cacheProgress.cached / Math.max(1, cacheProgress.total || chapters.length)) * 100))}%` }"
                ></div>
              </div>
            </div>

            <div class="settings-section-title" style="margin-bottom: 10px;">
              从当前章起缓存
            </div>
            <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-bottom: 16px;">
              <button
                type="button"
                class="button secondary"
                :disabled="cachingBusy"
                @click="triggerBatchCache(20)"
              >
                缓存后 20 章
              </button>
              <button
                type="button"
                class="button secondary"
                :disabled="cachingBusy"
                @click="triggerBatchCache(50)"
              >
                缓存后 50 章
              </button>
              <button
                type="button"
                class="button secondary"
                :disabled="cachingBusy"
                @click="triggerBatchCache(100)"
              >
                缓存后 100 章
              </button>
              <button
                type="button"
                class="button primary"
                :disabled="cachingBusy"
                @click="triggerBatchCache(0)"
              >
                缓存剩余章节
              </button>
            </div>

            <div v-if="cachingBusy" class="empty" style="padding: 16px 0;">
              <LoaderCircle class="spin" :size="20" />
              <p style="font-size: 13px; margin-top: 8px;">正在下载章节…</p>
            </div>
          </div>
        </div>
      </div>

      <!-- Main Text Reading Area: Supports Scroll or Slide Mode -->
      <div
        ref="scroller"
        :class="['reading-scroll', `mode-${prefs.pageMode}`, { 'adaptive-fill': prefs.adaptiveWidth }]"
        :inert="!!overlay"
        role="region"
        @click="onReaderBodyClick"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
        @wheel.passive="onWheel"
        tabindex="0"
        aria-label="正文"
        @scroll.passive="onScroll"
      >
        <div v-if="!content && (loading || chapterLoading)" class="reading-paper" role="status">
          <span class="eyebrow">{{ book?.title || '阅读' }}</span>
          <p v-if="slow" class="text-center">正在打开正文…</p>
        </div>

        <article
          v-else-if="content"
          class="reading-paper"
          :style="{
            maxWidth: prefs.adaptiveWidth ? '100%' : `${prefs.width}px`,
            fontSize: `${prefs.fontSize}px`,
            lineHeight: prefs.lineHeight,
            fontFamily: currentFont
          }"
        >
          <!-- Subtle Top Chapter Info -->
          <span class="eyebrow">
            {{ book?.title }}<template v-if="topChapterCounter"> · {{ topChapterCounter }}</template>
            <span v-if="prefs.pageMode === 'slide' && totalSlidePages > 1" class="slide-page-badge">
              (第 {{ slidePage + 1 }}/{{ totalSlidePages }} 屏)
            </span>
          </span>
          <h1>
            {{ currentChapterName }}
            <span v-if="isFromCache" class="offline-badge">离线已缓存</span>
          </h1>

          <div class="chapter-text" :style="{ textAlign: prefs.textAlign }">
            <p
              v-for="(p, i) in paragraphs"
              :key="i"
              :data-paragraph="i"
              :class="['chapter-paragraph', { 'tts-active-paragraph': ttsActive && ttsIndex === i }]"
            >
              {{ p }}
            </p>
          </div>

          <div v-if="!content.content" class="empty-chapter-fallback">
            <p class="muted">未解析到正文内容。</p>
            <div class="actions" style="justify-content: center; margin-top: 12px;">
              <button type="button" class="secondary" @click="openChapter(content.id, 0, false)">
                <RefreshCw :size="15" /> 重新获取本章
              </button>
              <button v-if="book?.kind === 'online'" type="button" class="primary" @click="openChangeSourceModal">
                <Shuffle :size="15" /> 一键换源
              </button>
            </div>
          </div>

          <!-- In paged mode the floating toolbar provides navigation outside the columns. -->
          <template v-if="prefs.pageMode === 'scroll'">
          <div class="chapter-end">
            <span></span>
            本章完
            <span></span>
          </div>

          <!-- Bottom Navigation Pills -->
          <div class="chapter-navigation">
            <button
              :disabled="index <= 0 || saving"
              @click="openChapter(chapters[index - 1].id)"
              title="上一章"
            >
              <ChevronLeft :size="18" />
              上一章
            </button>
            <button
              class="primary"
              :disabled="index < 0 || index >= chapters.length - 1 || saving"
              @click="openChapter(chapters[index + 1].id)"
              title="下一章"
            >
              下一章
              <ChevronRight :size="18" />
            </button>
          </div>

          <!-- Tap for Next Chapter Prompt (触底翻页) -->
          <div
            v-if="index < chapters.length - 1"
            class="touch-next-chapter-card"
            @click.stop="openChapter(chapters[index + 1].id)"
          >
            <span>下一章</span>
            <strong>{{ formatChapterTitle(convertText(chapters[index + 1]?.title || '')) }}</strong>
            <ChevronRight :size="16" />
          </div>

          <p v-if="index === chapters.length - 1" class="fine-print text-center" style="margin-top: 36px;">已是最后一章</p>
          </template>
        </article>

        <div v-else-if="!error" class="empty" style="padding-top: 140px;">
          <h2>暂无可读章节</h2>
          <a :href="`#/book/${id(bookId)}`" class="button secondary" style="margin-top: 16px;">返回书籍</a>
        </div>
      </div>

      <!-- Immersive Micro Status Bar (Bottom Edge Indicator when HUD is hidden) -->
      <div
        v-if="content && !showControls && !panel && !changeSourceOpen"
        class="reader-micro-status"
        aria-hidden="true"
      >
        <span class="micro-chapter-title">{{ currentChapterName }}</span>
        <span class="micro-progress-info">
          <template v-if="index >= 0 && chapters.length > 0">{{ index + 1 }}/{{ chapters.length }}</template>
          <template v-if="prefs.pageMode === 'slide'">
            · {{ slidePage + 1 }}/{{ totalSlidePages }} 页
          </template>
          <template v-else>
            · {{ Math.round(position * 100) }}%
          </template>
        </span>
        <span v-if="currentTimeStr" class="micro-time-battery">
          {{ currentTimeStr }}<template v-if="batteryLevel"> · 🔋{{ batteryLevel }}</template>
        </span>
      </div>
    </div>

    <!-- Floating Bottom Control Capsule -->
    <footer class="reader-floating-footer" :class="{ hidden: !showControls || overlay }" :inert="!showControls || !!overlay">
      <!-- Upper: Progress scrub & Chapter jumps -->
      <div class="reader-footer-progress-row">
        <button
          class="footer-step-btn"
          :disabled="index <= 0 || saving"
          @click="openChapter(chapters[index - 1].id)"
          title="上一章"
          aria-label="上一章"
        >
          <ChevronLeft :size="15" />
          <span>上一章</span>
        </button>

        <div class="reader-progress-group">
          <input
            class="reader-footer-slider"
            type="range"
            :disabled="!content || chapterLoading"
            :aria-valuetext="`${Math.round(position * 100)}%`"
            min="0"
            max="100"
            step="1"
            :value="Math.round(position * 100)"
            @input="onSliderScrub"
            aria-label="章内进度快速拖动"
          />
          <span class="footer-progress-text">{{ Math.round(position * 100) }}%</span>
        </div>

        <button
          class="footer-step-btn"
          :disabled="index >= chapters.length - 1 || saving"
          @click="openChapter(chapters[index + 1].id)"
          title="下一章"
          aria-label="下一章"
        >
          <span>下一章</span>
          <ChevronRight :size="15" />
        </button>
      </div>

      <!-- Lower: Action Bar (TOC, Night/Day, Settings, Flip Mode, Change Source, Save) -->
      <div class="reader-footer-nav-row">
        <button
          class="footer-nav-item"
          :class="{ selected: panel === 'toc' }"
          @click="toggle('toc')"
          aria-label="章节目录"
        >
          <List :size="18" />
          <span>目录</span>
        </button>

        <button
          class="footer-nav-item"
          @click="toggleNightMode"
          :aria-label="isNightMode ? '日间模式' : '夜间模式'"
        >
          <Sun v-if="isNightMode" :size="18" />
          <Moon v-else :size="18" />
          <span>{{ isNightMode ? '日间' : '夜间' }}</span>
        </button>

        <button
          class="footer-nav-item"
          :class="{ selected: panel === 'settings' }"
          @click="toggle('settings')"
          aria-label="阅读设置"
        >
          <Settings2 :size="18" />
          <span>设置</span>
        </button>

        <button
          class="footer-nav-item"
          @click="prefs.pageMode = prefs.pageMode === 'slide' ? 'scroll' : 'slide'"
          :aria-label="prefs.pageMode === 'slide' ? '横滑翻页' : '竖卷阅读'"
        >
          <Columns v-if="prefs.pageMode === 'slide'" :size="18" />
          <Scroll v-else :size="18" />
          <span>{{ prefs.pageMode === 'slide' ? '横滑' : '竖滚' }}</span>
        </button>

        <button
          v-if="book?.kind === 'online'"
          class="footer-nav-item"
          :class="{ selected: changeSourceOpen }"
          @click="openChangeSourceModal"
          aria-label="换源"
        >
          <Shuffle :size="18" />
          <span>换源</span>
        </button>

        <button
          class="footer-nav-item"
          :disabled="saving || !dirty || conflict || chapterLoading"
          @click="saveProgress"
          aria-label="立即同步进度"
          :title="dirty ? '立即同步' : '已同步'"
        >
          <Save :size="18" />
          <span>{{ saving ? '同步中' : (dirty ? '立即同步' : '已同步') }}</span>
        </button>
      </div>
    </footer>
    <!-- Floating TTS Audio Player Capsule -->
    <div v-if="ttsActive" class="reader-tts-capsule" :inert="!!overlay" role="group" aria-label="听书控制">
      <div class="tts-capsule-info">
        <Headphones :size="15" />
        <span>{{ ttsIndex + 1 }}/{{ paragraphs.length }}段</span>
      </div>
      <div class="tts-capsule-controls">
        <button class="icon-button" :disabled="ttsIndex <= 0 || chapterLoading" @click="prevTtsParagraph" title="上一段" aria-label="上一段">
          <ChevronLeft :size="15" />
        </button>
        <button
          class="icon-button tts-play-btn"
          @click="ttsPlaying ? pauseTts() : resumeTts()"
          :title="ttsPlaying ? '暂停朗读' : '继续朗读'"
          :aria-label="ttsPlaying ? '暂停朗读' : '继续朗读'"
        >
          <Pause v-if="ttsPlaying" :size="15" />
          <Play v-else :size="15" />
        </button>
        <button class="icon-button" :disabled="ttsIndex >= paragraphs.length - 1 || chapterLoading" @click="nextTtsParagraph" title="下一段" aria-label="下一段">
          <ChevronRight :size="15" />
        </button>
        <button class="icon-button" @click="stopTts" title="停止听书" aria-label="停止听书">
          <Square :size="13" />
        </button>
      </div>
      <select aria-label="朗读速度" :value="ttsRate" @change="setTtsRate(Number(($event.target as HTMLSelectElement).value))">
        <option v-for="r in [0.8, 1, 1.2, 1.5, 2]" :key="r" :value="r">{{ r }}×</option>
      </select>
    </div>
  </div>
</template>

<style src="../styles/reader-access.css"></style>