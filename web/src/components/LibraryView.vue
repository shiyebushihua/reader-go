<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted, onActivated, onDeactivated, nextTick } from 'vue'
import AppearanceControl from './AppearanceControl.vue'
import ResumeCard from './ResumeCard.vue'
import { query, group, sort, viewMode, density, page, pageSize, status, anchor, continuous } from '../stores/shelfView'
import {
  Plus,
  Search,
  BookOpen,
  ArrowUpRight,
  Upload,
  FileText,
  LoaderCircle,
  RefreshCw,
  Library,
  ChevronLeft,
  ChevronRight,
  Trash2,
  LayoutGrid,
  List as ListIcon,
  Ellipsis, HardDrive, CheckCircle2, Circle,
  Lock, LockOpen, Eye, EyeOff, X
} from 'lucide-vue-next'
import { api, id, message, getVaultStatus, unlockVault, lockVault, setBookPrivacy, offlineOnly } from '../api'
import { removeBookCache } from '../offline'
import { showConfirm } from '../confirm'
import type { Book } from '../types'
import BookCover from './BookCover.vue'
import LibraryCache from './LibraryCache.vue'
import {
  books, load, loaded, loading, refreshing, loadError, progressInfo, session, updateShelf,
  vaultMode, vaultUnlocked, privateBooks, privateLoaded, privateLoading, privateLoadError,
  loadPrivate, resetVaultState, moveBookPrivacyInStore
} from '../stores/library'

const props = defineProps<{ importMode: boolean }>()

const error = ref('')
const notice = ref('')
const removing = ref(false)
const movingPrivacy = ref(false)
const managing = ref(false)
const selected = ref(new Set<string>())
const menu = ref('')
const showVaultModal = ref(false)
const vaultPassword = ref('')
const showVaultPassword = ref(false)
const vaultBusy = ref(false)
const vaultError = ref('')
const vaultInput = ref<HTMLInputElement | null>(null)

const activeBooks = computed(() => (vaultMode.value ? privateBooks.value : books.value))
const activeLoaded = computed(() => (vaultMode.value ? privateLoaded.value : loaded.value))
const activeLoading = computed(() => (vaultMode.value ? privateLoading.value : loading.value))
const activeLoadError = computed(() => (vaultMode.value ? privateLoadError.value : loadError.value))
async function toggleMenu(key: string) {
  menu.value = menu.value === key ? '' : key
  await nextTick()
  const options = shelf.value?.querySelector<HTMLElement>('.shelf-options')
  if (!options) return
  const left = options.getBoundingClientRect().left
  if (left < 8) options.style.right = `${left - 8}px`
}
const cacheOpen = ref(false)
const file = ref<File | null>(null)
const importing = ref(false)
const dragging = ref(false)
const imported = ref<Book | null>(null)

const shelf = ref<HTMLElement>()
const optionsOpen = ref(false)
function remember() {
  if (cacheOpen.value || !shelf.value) return
  const active = [...shelf.value.querySelectorAll<HTMLElement>('[data-book]')].find(el => el.getBoundingClientRect().bottom > 40)
  anchor.y = window.scrollY
  anchor.id = active?.dataset.book || ''
  anchor.offset = active?.getBoundingClientRect().top || 0
}
async function restore() {
  if (cacheOpen.value || !shelf.value || !anchor.y) return
  const n = filtered.value.findIndex(book => book.id === anchor.id)
  if (n >= 0) {
    const target = Math.floor(n / pageSize.value) + 1
    page.value = continuous.value ? Math.max(page.value, target) : target
  }
  await nextTick()
  if (!shelf.value?.isConnected || cacheOpen.value) return
  const item = [...shelf.value.querySelectorAll<HTMLElement>('[data-book]')].find(el => el.dataset.book === anchor.id)
  window.scrollTo(0, item ? scrollY + item.getBoundingClientRect().top - anchor.offset : anchor.y)
}
async function turn(target: number) {
  page.value = target
  await nextTick()
  if (continuous.value) return
  shelf.value?.focus({ preventScroll: true })
  shelf.value?.scrollIntoView({ block: 'start' })
}
const states = [['', '全部'], ['reading', '在读'], ['new', '未读'], ['done', '读完']]
function stateOf(book: Book) {
  if (!book.progress) return 'new'
  return book.progress.chapterIndex === book.chapterCount - 1 && book.progress.position >= .999 ? 'done' : 'reading'
}

function cleanAuthor(author: string): string {
  if (!author) return '佚名'
  return author.replace(/^(作者|著者|编著|著)[:：\s]*/i, '').trim() || '佚名'
}

const groups = computed(() => [...new Set(activeBooks.value.map(b => b.group).filter(Boolean))])

const duplicates = computed(() => {
  const titles = new Set<string>()
  const repeated = new Set<string>()
  for (const book of activeBooks.value) {
    const title = book.title.trim()
    if (titles.has(title)) repeated.add(title)
    titles.add(title)
  }
  return repeated
})

const filtered = computed(() => {
  const list = activeBooks.value.filter(
    b => (!status.value || stateOf(b) === status.value) && (!group.value || b.group === group.value) && `${b.title} ${b.author}`.toLowerCase().includes(query.value.trim().toLowerCase())
  )
  if (sort.value === 'title') {
    return [...list].sort((a, b) => a.title.localeCompare(b.title, 'zh-CN'))
  }
  return list
})

const totalPages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize.value)))
const pagedBooks = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filtered.value.slice(continuous.value ? 0 : start, start + pageSize.value)
})

watch([query, group, sort, status, continuous, pageSize, vaultMode], () => {
  page.value = 1
})

const recent = computed(() => activeBooks.value.filter(b => b.progress).slice(0, 5))

watch(totalPages, count => { page.value = Math.min(page.value, count) })
watch(groups, list => { if (!list.includes(group.value)) group.value = '' })
watch(activeBooks, list => {
  const ids = new Set(list.map(b => b.id))
  selected.value.forEach(key => { if (!ids.has(key)) selected.value.delete(key) })
  if (!list.length) finishManaging()
})
watch([query, group, sort, status, continuous, pageSize, vaultMode], finishManaging)

function finishManaging() {
  managing.value = false
  selected.value.clear()
}

function toggle(book: Book) {
  if (removing.value) return
  if (!selected.value.delete(book.id)) selected.value.add(book.id)
}

function selectPage() {
  const all = pagedBooks.value.every(b => selected.value.has(b.id))
  for (const b of pagedBooks.value) {
    if (all) selected.value.delete(b.id)
    else selected.value.add(b.id)
  }
}

let hold: number | undefined
let origin = [0, 0]
let suppressClick = ''
function cancelHold() {
  window.clearTimeout(hold)
  hold = undefined
}
function startHold(event: PointerEvent, book: Book) {
  cancelHold()
  suppressClick = ''
  if (event.pointerType !== 'touch' || !event.isPrimary || managing.value || removing.value || (event.target as Element).closest('.shelf-menu')) return
  origin = [event.clientX, event.clientY]
  hold = window.setTimeout(() => {
    menu.value = ''
    managing.value = true
    selected.value.add(book.id)
    suppressClick = book.id
  }, 520)
}
function moveHold(event: PointerEvent) {
  if (hold !== undefined && Math.hypot(event.clientX - origin[0], event.clientY - origin[1]) > 10) cancelHold()
}
function cardClick(event: MouseEvent, book: Book) {
  if (!managing.value) return
  event.preventDefault()
  event.stopPropagation()
  if (suppressClick !== book.id || event.detail === 0) toggle(book)
  suppressClick = ''
}
function closeMenu(event: Event) {
  if (!(event.target as Element)?.closest?.('.shelf-menu')) menu.value = ''
}
function syncCache() {
  const closing = cacheOpen.value
  cacheOpen.value = !props.importMode && new URLSearchParams(location.hash.split('?')[1]).get('cache') === '1'
  menu.value = ''
  if (closing && !cacheOpen.value && location.hash === '#/library') void nextTick(restore)
}

function select(f?: File) {
  if (importing.value) return
  error.value = ''
  imported.value = null
  file.value = null
  if (!f) return
  if (!/\.(txt|epub)$/i.test(f.name)) {
    error.value = '请选择 .txt 或 .epub 文件。'
    return
  }
  if (!f.size) {
    error.value = '文件为空，请选择包含有效正文的文件。'
    return
  }
  if (f.size > 100 * 1024 * 1024) {
    error.value = '文件超过服务端 100MB 限制，请精简后重新上传。'
    return
  }
  file.value = f
}

function dropped(e: DragEvent) {
  dragging.value = false
  if (importing.value) return
  select(e.dataTransfer?.files[0])
}

async function upload() {
  if (!file.value || importing.value) return
  importing.value = true
  error.value = ''
  const body = new FormData()
  body.append('file', file.value)
  const epoch = session.value
  try {
    const result = await api<Book>('/imports', 'POST', body)
    if (session.value !== epoch) return
    imported.value = result
    if (result) updateShelf(epoch, result.id, result)
    file.value = null
  } catch (e) {
    error.value = message(e)
  } finally {
    importing.value = false
  }
}

async function openVault() {
  if (offlineOnly.value || vaultBusy.value) return
  vaultError.value = ''
  error.value = ''
  notice.value = ''
  if (vaultUnlocked.value) {
    vaultMode.value = true
    cacheOpen.value = false
    await loadPrivate(true)
    return
  }
  try {
    const st = await getVaultStatus()
    if (st?.unlocked) {
      vaultUnlocked.value = true
      vaultMode.value = true
      cacheOpen.value = false
      await loadPrivate(true)
      return
    }
  } catch {
    // Fall through to password modal
  }
  vaultPassword.value = ''
  showVaultPassword.value = false
  showVaultModal.value = true
  await nextTick()
  vaultInput.value?.focus()
}

function closeVaultModal() {
  if (vaultBusy.value) return
  showVaultModal.value = false
  vaultPassword.value = ''
  vaultError.value = ''
  showVaultPassword.value = false
}

async function submitVaultUnlock() {
  if (vaultBusy.value) return
  if (!vaultPassword.value) {
    vaultError.value = '请输入登录密码'
    vaultInput.value?.focus()
    return
  }
  vaultBusy.value = true
  vaultError.value = ''
  try {
    await unlockVault(vaultPassword.value)
    vaultPassword.value = ''
    showVaultPassword.value = false
    showVaultModal.value = false
    vaultUnlocked.value = true
    vaultMode.value = true
    cacheOpen.value = false
    await loadPrivate(true)
  } catch (e) {
    vaultError.value = message(e)
    await nextTick()
    vaultInput.value?.focus()
    vaultInput.value?.select()
  } finally {
    vaultBusy.value = false
  }
}

async function exitVault() {
  if (vaultBusy.value) return
  vaultBusy.value = true
  notice.value = ''
  error.value = ''
  try {
    await lockVault()
  } catch {
    // Always lock local state even if request fails
  } finally {
    resetVaultState()
    vaultBusy.value = false
    void load()
  }
}

async function togglePrivacy(targets: Book[], toPrivate: boolean) {
  menu.value = ''
  if (!targets.length || movingPrivacy.value || removing.value) return
  const epoch = session.value
  movingPrivacy.value = true
  error.value = notice.value = ''
  let count = 0
  try {
    for (const book of targets) {
      if (epoch !== session.value) return
      try {
        const updated = await setBookPrivacy(book.id, toPrivate)
        if (epoch !== session.value) return
        moveBookPrivacyInStore(epoch, updated || book, toPrivate)
        if (toPrivate) {
          await removeBookCache(book.id).catch(() => {})
        }
        count++
      } catch (e) {
        error.value = `《${book.title}》操作失败：${message(e)}`
      }
    }
    if (count > 0) {
      notice.value = toPrivate
        ? (targets.length === 1 ? '已移入隐私空间。' : `已将 ${count} 本书移入隐私空间。`)
        : (targets.length === 1 ? '已移出隐私空间。' : `已将 ${count} 本书移出隐私空间。`)
    }
    if (count === targets.length) finishManaging()
  } finally {
    movingPrivacy.value = false
  }
}

function refreshShelf() {
  if (vaultMode.value) {
    void loadPrivate(true)
  } else {
    void load(true)
  }
}

async function removeBooks(targets: Book[]) {
  menu.value = ''
  if (!targets.length || removing.value) return
  const epoch = session.value
  removing.value = true
  try {
    const name = targets.length === 1 ? `《${targets[0].title}》` : `选中的 ${targets.length} 本书`
    const ok = await showConfirm({ title: '移除书籍', message: `确定从书架移除${name}并清理本机缓存吗？`, confirmText: '确认移除', cancelText: '取消', danger: true })
    if (!ok || epoch !== session.value) return
    error.value = notice.value = ''
    let count = 0
    let cleanupFailures = 0
    for (const book of targets) {
      if (epoch !== session.value) return
      try {
        await api(`/books/${id(book.id)}`, 'DELETE')
      } catch (e) {
        error.value = `《${book.title}》移除失败：${message(e)}`
        continue
      }
      if (epoch !== session.value) return
      updateShelf(epoch, book.id)
      count++
      try {
        await removeBookCache(book.id)
      } catch {
        cleanupFailures++
      }
    }
    notice.value = `已从书架移除 ${count} / ${targets.length} 本。`
    if (cleanupFailures) error.value += ` ${cleanupFailures} 本已移除，但本机缓存清理失败。`
    if (count === targets.length) finishManaging()
  } finally {
    removing.value = false
  }
}

let attached = false
function attach() {
  if (props.importMode || attached) return
  attached = true
  syncCache()
  window.addEventListener('hashchange', syncCache)
  document.addEventListener('click', closeMenu)
  document.addEventListener('focusin', closeMenu)
  window.addEventListener('before-route-change', remember)
  void restore()
  if (vaultMode.value) void loadPrivate()
  else void load()
}
function detach() {
  attached = false
  menu.value = ''
  cacheOpen.value = false
  finishManaging()
  cancelHold()
  window.removeEventListener('before-route-change', remember)
  window.removeEventListener('hashchange', syncCache)
  document.removeEventListener('click', closeMenu)
  document.removeEventListener('focusin', closeMenu)
}
onMounted(attach)
onActivated(attach)
onDeactivated(detach)
onUnmounted(detach)
</script>

<template>
  <header :class="['page-header', importMode ? 'import-header' : 'shelf-header']">
    <div>
      <h1>
        <LockOpen v-if="!importMode && vaultMode" :size="20" class="vault-title-icon" />
        {{ importMode ? '导入书籍' : vaultMode ? '隐私空间' : '我的书架' }}
        <span v-if="!importMode && activeLoaded" class="count">{{ activeBooks.length }}</span>
      </h1>
      
    </div>
    <div class="header-actions">
      <AppearanceControl />
      <button v-if="!importMode && vaultMode" type="button" class="button secondary" :disabled="vaultBusy" @click="exitVault">
        <Lock :size="15" />锁定退出
      </button>
      <a v-else-if="!importMode" class="button primary" href="#/import">
        <Plus :size="17" />导入<span class="import-label">书籍</span>
      </a>
    </div>
  </header>

  <div v-if="error" class="error" role="alert">
    {{ error }} <button class="text-button" @click="error = ''">关闭</button>
  </div>
  <div v-if="!importMode && activeLoadError" class="error" role="alert">
    {{ activeLoadError }} <button class="text-button" @click="refreshShelf">重试</button>
  </div>
  <div v-if="notice" class="success" role="status">
    {{ notice }}
  </div>

  <!-- 导入页面分步向导模式 -->
  <template v-if="importMode">
    <section class="import-stepper-wrap">
      <form class="panel import-stepper-panel" @submit.prevent="upload">
        

        <div
          :class="['dropzone', { dragging, 'has-file': !!file }]"
          @dragover.prevent="dragging = true"
          @dragleave.prevent="dragging = false"
          @drop.prevent="dropped"
        >
          <span class="round-icon">
            <Upload :size="26" />
          </span>
          <h2>{{ file ? file.name : '拖放或选择电子书' }}</h2>
          <p>
            {{
              file
                ? `${(file.size / 1024 / 1024).toFixed(2)} MB`
                : '支持 TXT / EPUB'
            }}
          </p>

          <label class="button secondary file-picker-trigger">
            <FileText :size="16" />
            <span>{{ file ? '重新选择' : '选择文件' }}</span>
            <input
              type="file"
              accept=".txt,.epub"
              :disabled="importing"
              @change="select(($event.target as HTMLInputElement).files?.[0])"
            />
          </label>
        </div>

        <!-- 主导入按钮：未选文件时不误导，选好后高亮 -->
        <div class="import-action-bar">
          <button
            v-if="file"
            type="submit"
            class="button primary wide import-execute-btn"
            :disabled="importing"
          >
            <LoaderCircle v-if="importing" class="spin" :size="18" />
            <Upload v-else :size="18" />
            {{ importing ? '正在导入…' : '导入书架' }}
          </button>
          
        </div>

        
      </form>

      
    </section>

    <!-- 导入成功反馈 -->
    <div v-if="imported" class="success import-success" role="status">
      <div>
        <strong>《{{ imported.title }}》已加入书架</strong>
        <p>共 {{ imported.chapterCount }} 章</p>
      </div>
      <div class="actions">
        <a class="button primary" :href="`#/read/${id(imported.id)}`">
          <BookOpen :size="18" />立即阅读
        </a>
        <a class="button secondary" :href="`#/book/${id(imported.id)}`">
          书籍详情<ArrowUpRight :size="17" />
        </a>
      </div>
    </div>
  </template>

  <!-- 正常书架 / 隐私空间页面 -->
  <template v-else>
    <ResumeCard v-if="!cacheOpen && !managing && recent.length" :recent="recent" />
    <div class="shelf-tools">
      <a v-if="!vaultMode" class="button secondary small" href="#/library?cache=1" :aria-expanded="cacheOpen"><HardDrive :size="16" />本机缓存</a>
      <button v-if="activeBooks.length && !managing" class="button secondary small" @click="managing = true">批量管理</button>
      <button class="text-button shelf-display" :aria-expanded="optionsOpen" @click="optionsOpen = !optionsOpen">显示设置</button>
      <button
        v-if="!vaultMode && !offlineOnly"
        type="button"
        class="vault-trigger"
        aria-label="隐私空间"
        title="隐私空间"
        @click="openVault"
      >
        <Lock :size="14" />
      </button>
    </div>
    <LibraryCache v-if="cacheOpen && !vaultMode" />
    <section v-if="optionsOpen" class="shelf-preferences panel">
      <label>书架密度<select v-model="density"><option value="relaxed">舒适</option><option value="standard">标准</option><option value="compact">紧凑</option></select></label>
      <label>浏览方式<select v-model="continuous"><option :value="true">连续加载</option><option :value="false">分页浏览</option></select></label>
    </section>

    <!-- 工具栏：分组过滤、搜索、排序、视图切换 -->
    <div class="library-toolbar">
      <div class="tabs">
        <button v-for="[value,label] in states" :key="value" :class="{ selected: status === value }" :aria-pressed="status === value" @click="status = value">{{ label }}</button>
        <select v-if="groups.length" v-model="group" aria-label="书籍分组"><option value="">全部分组</option><option v-for="g in groups" :key="g">{{ g }}</option></select>
      </div>
      <div class="toolbar-controls">
        <label class="search-input">
          <Search :size="16" />
          <input v-model="query" aria-label="筛选书架藏书" placeholder="搜索书名或作者…" />
        </label>
        <select v-model="sort" aria-label="书架排序方式">
          <option value="recent">最近阅读</option>
          <option value="title">书名排序</option>
        </select>
        <div class="view-mode-toggle" role="group" aria-label="视图切换">
          <button
            type="button"
            :class="['icon-button', { active: viewMode === 'grid' }]"
            @click="viewMode = 'grid'"
            title="网格视图"
            aria-label="网格视图"
          >
            <LayoutGrid :size="16" />
          </button>
          <button
            type="button"
            :class="['icon-button', { active: viewMode === 'list' }]"
            @click="viewMode = 'list'"
            title="列表视图"
            aria-label="列表视图"
          >
            <ListIcon :size="16" />
          </button>
        </div>
        <button class="icon-button" @click="refreshShelf" :disabled="activeLoading || refreshing" aria-label="刷新书架" title="刷新书架">
          <RefreshCw :class="{ spin: refreshing }" :size="16" />
        </button>
      </div>
    </div>

    <div v-if="managing" class="shelf-tools selection-bar">
      <strong>已选 {{ selected.size }} 本</strong>
      <button class="button secondary small" :disabled="removing || movingPrivacy" @click="selectPage">{{ pagedBooks.every(b => selected.has(b.id)) ? '取消本页' : '全选本页' }}</button>
      <button v-if="!offlineOnly" class="button secondary small" :disabled="removing || movingPrivacy || !selected.size" @click="togglePrivacy(activeBooks.filter(b => selected.has(b.id)), !vaultMode)">
        <component :is="vaultMode ? LockOpen : Lock" :size="15" />{{ vaultMode ? '移出隐私空间' : '移入隐私空间' }}
      </button>
      <button class="button secondary small" :disabled="removing || movingPrivacy || !selected.size" @click="removeBooks(activeBooks.filter(b => selected.has(b.id)))"><Trash2 :size="15" />移除</button>
      <button class="text-button" :disabled="removing || movingPrivacy" @click="finishManaging">取消</button>
    </div>
    <div v-if="activeLoading && !activeBooks.length" class="book-grid" aria-label="正在加载书架" aria-busy="true">
      <div v-for="n in 6" :key="n" class="skeleton-book">
        <div class="skeleton"></div>
        <span class="skeleton"></span>
      </div>
    </div>

    <!-- 空书架 / 空隐私空间 -->
    <section v-else-if="!activeBooks.length && activeLoaded" class="empty shelf-empty">
      <span class="round-icon">
        <Lock v-if="vaultMode" :size="28" />
        <Library v-else :size="32" />
      </span>
      <h2>{{ vaultMode ? '隐私空间暂无书籍' : '暂无书籍' }}</h2>
      <p v-if="vaultMode" class="muted">在普通书架点击书籍右上角 ··· 选择「移入隐私空间」，即可将书籍收纳于此。</p>
      <div class="actions">
        <template v-if="vaultMode">
          <button class="button secondary" :disabled="vaultBusy" @click="exitVault">锁定并返回书架</button>
        </template>
        <template v-else>
          <a class="button primary" href="#/import"><Plus :size="18" />导入书籍</a>
          <a class="button secondary" href="#/search">搜索书籍<ArrowUpRight :size="17" /></a>
        </template>
      </div>
    </section>

    <!-- 筛选无匹配结果：联动搜索引导 -->
    <section v-else-if="!filtered.length && activeLoaded" class="empty filter-empty">
      <Search :size="32" />
      <h2>{{ query ? `未找到“${query}”` : '这个分类还没有书' }}</h2>
      <div class="actions">
        <a v-if="query" class="button primary" :href="`#/search?q=${encodeURIComponent(query)}`">
          搜索《{{ query }}》<ArrowUpRight :size="17" />
        </a>
        <button class="button secondary" @click="query = ''; group = ''; status = ''">清除筛选</button>
      </div>
    </section>

    <!-- 书籍列表展示区 -->
    <template v-else-if="filtered.length">
      <div ref="shelf" :class="viewMode === 'grid' ? 'book-grid' : 'book-list'" :data-density="density" tabindex="-1" aria-label="书架藏书">
        <article v-for="(book, index) in pagedBooks" :key="book.id" :data-book="book.id"
          :class="['shelf-item', viewMode === 'grid' ? 'book-card' : 'book-list-item', { chosen: selected.has(book.id) }]"
          @pointerdown="startHold($event, book)" @pointermove="moveHold"
          @contextmenu="(hold !== undefined || managing) && $event.preventDefault()"
          @pointerup="cancelHold" @pointercancel="cancelHold" @pointerleave="cancelHold"
          @click.capture="cardClick($event, book)"
        >
          <a class="shelf-cover" :href="managing ? undefined : `#/read/${id(book.id)}`" :aria-label="`${book.progress ? '继续阅读' : '立即阅读'} ${book.title}`">
            <BookCover :title="book.title" :kind="book.kind" :index="index" />
          </a>
          <div class="book-meta">
            <h3 :title="book.title"><a :href="managing ? undefined : `#/book/${id(book.id)}`">{{ book.title }}</a></h3>
            <p class="book-author">{{ cleanAuthor(book.author) }} · {{ book.chapterCount }} 章</p>
            <span :class="['book-source-tag', { 'duplicate-source': duplicates.has(book.title.trim()) }]">{{ book.sourceName || (book.kind === 'online' ? '网络书源' : '本地导入') }}</span>
            <p v-if="book.progress?.chapterTitle" :title="book.progress.chapterTitle">{{ book.progress.chapterTitle }}</p>
            <div class="shelf-progress" :title="progressInfo(book).label">{{ stateOf(book) === 'done' ? '已读完' : progressInfo(book).label.split(' · ').pop() }}</div>
            <div v-if="book.progress" class="progress-track"><span :style="{ width: `${progressInfo(book).percent}%` }"></span></div>
          </div>
          <div class="shelf-menu" @keydown.esc="menu = ''">
            <button v-if="managing" class="icon-button" :aria-pressed="selected.has(book.id)" :aria-label="`选择 ${book.title}`" :disabled="removing">
              <CheckCircle2 v-if="selected.has(book.id)" :size="20" /><Circle v-else :size="20" />
            </button>
            <template v-else>
              <button class="icon-button" :aria-label="`更多操作 ${book.title}`" :aria-expanded="menu === book.id" @click="toggleMenu(book.id)"><Ellipsis :size="20" /></button>
              <div v-if="menu === book.id" class="shelf-options">
                <a :href="`#/read/${id(book.id)}`">{{ book.progress ? '继续阅读' : '立即阅读' }}</a>
                <a :href="`#/book/${id(book.id)}`">书籍详情与目录</a>
                <button v-if="!offlineOnly" :disabled="removing || movingPrivacy" @click="togglePrivacy([book], !vaultMode)">{{ vaultMode ? '移出隐私空间' : '移入隐私空间' }}</button>
                <button @click="menu = ''; managing = true; toggle(book)">批量管理</button>
                <button :disabled="removing || movingPrivacy" @click="removeBooks([book])">从书架移除</button>
              </div>
            </template>
          </div>
        </article>
      </div>

      <!-- 书架分页栏 -->
      <button v-if="continuous && page < totalPages" class="wide" @click="turn(page + 1)">加载更多 · 已显示 {{ pagedBooks.length }} / {{ filtered.length }}</button>
      <div class="pagination-bar" v-if="!continuous && filtered.length > 5">
        <div class="pagination-info">
          <span>第 {{ page }} / {{ totalPages }} 页 (共 {{ filtered.length }} 本)</span>
          <select v-model="pageSize" @change="page = 1" aria-label="每页显示本数" class="page-size-select">
            <option :value="5">5 本/页</option>
            <option :value="6">6 本/页</option>
            <option :value="12">12 本/页</option>
            <option :value="24">24 本/页</option>
          </select>
        </div>
        <div class="pagination-controls">
          <button
            class="secondary pagination-btn"
            :disabled="page <= 1"
            @click="turn(page - 1)"
          >
            <ChevronLeft :size="16" /> 上一页
          </button>
          <span class="pagination-current">{{ page }}</span>
          <button
            class="secondary pagination-btn"
            :disabled="page >= totalPages"
            @click="turn(page + 1)"
          >
            下一页 <ChevronRight :size="16" />
          </button>
        </div>
      </div>

      <footer class="shelf-footer">
        共 {{ filtered.length }} 本
      </footer>
    </template>

    <!-- 隐私空间密码解锁弹窗 -->
    <div v-if="showVaultModal" class="vault-backdrop" role="presentation" @click.self="closeVaultModal" @keydown.esc="closeVaultModal">
      <form class="vault-modal panel" role="dialog" aria-modal="true" aria-labelledby="vault-modal-title" @submit.prevent="submitVaultUnlock">
        <div class="vault-modal-head">
          <div class="vault-modal-title-wrap">
            <Lock :size="17" />
            <h2 id="vault-modal-title">隐私空间</h2>
          </div>
          <button type="button" class="icon-button" aria-label="关闭" :disabled="vaultBusy" @click="closeVaultModal">
            <X :size="17" />
          </button>
        </div>
        <p class="vault-modal-desc">输入当前账号的登录密码以解锁隐私书架。</p>
        <div class="vault-input-wrap">
          <input
            ref="vaultInput"
            v-model="vaultPassword"
            :type="showVaultPassword ? 'text' : 'password'"
            autocomplete="current-password"
            placeholder="请输入登录密码"
            :disabled="vaultBusy"
            aria-label="登录密码"
          />
          <button
            type="button"
            class="icon-button vault-eye-btn"
            :aria-label="showVaultPassword ? '隐藏密码' : '显示密码'"
            @click="showVaultPassword = !showVaultPassword"
          >
            <EyeOff v-if="showVaultPassword" :size="16" />
            <Eye v-else :size="16" />
          </button>
        </div>
        <p v-if="vaultError" class="vault-error" role="alert">{{ vaultError }}</p>
        <div class="vault-modal-actions">
          <button type="button" class="button secondary" :disabled="vaultBusy" @click="closeVaultModal">取消</button>
          <button type="submit" class="button primary" :disabled="vaultBusy">
            <LoaderCircle v-if="vaultBusy" class="spin" :size="16" />
            <span>{{ vaultBusy ? '验证中…' : '解锁进入' }}</span>
          </button>
        </div>
      </form>
    </div>
  </template>
</template>

<style scoped>
.shelf-tools { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; flex-wrap: wrap; }
.vault-title-icon { display: inline-block; vertical-align: -3px; margin-right: 4px; opacity: 0.72; }
.vault-trigger {
  margin-left: auto;
  width: 32px;
  height: 32px;
  min-height: 32px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--muted, currentColor);
  opacity: 0.34;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: opacity 0.2s ease, background-color 0.2s ease;
}
.vault-trigger:hover,
.vault-trigger:focus-visible {
  opacity: 0.82;
  background: color-mix(in srgb, currentColor 10%, transparent);
}
.vault-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  background: rgba(15, 23, 42, 0.42);
  backdrop-filter: blur(4px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}
.vault-modal {
  width: 100%;
  max-width: 360px;
  padding: 20px;
  border-radius: 18px;
  box-shadow: var(--shadow-modal);
}
.vault-modal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}
.vault-modal-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
}
.vault-modal-title-wrap h2 {
  margin: 0;
  font-size: 17px;
}
.vault-modal-desc {
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--muted);
}
.vault-input-wrap {
  position: relative;
  display: flex;
  align-items: center;
}
.vault-input-wrap input {
  width: 100%;
  padding-right: 42px;
}
.vault-eye-btn {
  position: absolute;
  right: 4px;
  width: 34px;
  height: 34px;
  min-height: 34px;
  padding: 0;
  border: none;
  background: transparent;
}
.vault-error {
  margin: 10px 0 0;
  font-size: 13px;
  color: var(--danger, #b94539);
}
.vault-modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 18px;
}
.selection-bar { position: sticky; top: 64px; z-index: 6; padding: 10px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); font-size: 13px; }
.shelf-item { position: relative; min-width: 0; overflow: visible; cursor: default; user-select: none; -webkit-touch-callout: none; }
.shelf-item.chosen { outline: 2px solid var(--primary, #258478); border-radius: 12px; }
.shelf-cover { display: block; -webkit-touch-callout: none; }
.shelf-item.book-list-item { flex-direction: row; align-items: center; padding: 12px 48px 12px 12px; gap: 12px; }
.book-list-item .shelf-cover { flex: 0 0 72px; }
.book-list-item :deep(.book-cover) { width: 72px; height: 104px; min-height: 0; padding: 7px; }
.book-list-item :deep(.cover-title) { font-size: 12px; }
.book-list-item :deep(.cover-kind-tag) { display: none; }
.shelf-item .book-meta { flex: 1; min-width: 0; }
.book-meta h3 a:hover { text-decoration: underline; }
.book-meta p, .book-source-tag { display: block; max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.book-source-tag { width: fit-content; }
.shelf-progress { font-size: 12px; margin-top: 6px; font-variant-numeric: tabular-nums; }
.shelf-menu { position: absolute; right: 6px; top: 6px; z-index: 2; }
.shelf-menu .icon-button {
  width: 44px; height: 44px; padding: 0; border-radius: 50%;
  background: transparent; color: var(--ink); border: 0; box-shadow: none;
}
.book-grid .shelf-menu { top: 0; right: 0; }
.book-grid .shelf-menu .icon-button {
  /* Keep the contrast backing smaller than the touch target. */
  background: radial-gradient(circle, rgb(17 27 36 / 80%) 14px, transparent 15px);
  color: #fff;
}
.shelf-menu:has(.shelf-options) { z-index: 5; }
.shelf-options { position: absolute; right: 0; top: 100%; display: grid; width: 144px; padding: 6px; background: var(--surface); box-shadow: var(--shadow-modal); border: 1px solid var(--line); border-radius: 16px; }
.shelf-options > * { padding: 11px 8px; font-size: 13px; background: transparent; border: none; text-align: left; color: inherit; }
.shelf-options > *:hover { background: var(--line); }
.shelf-options button:last-child { color: var(--danger, #b94539); }
</style>
