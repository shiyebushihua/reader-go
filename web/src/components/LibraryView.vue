<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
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
  Ellipsis, HardDrive, CheckCircle2, Circle
} from 'lucide-vue-next'
import { api, id, message } from '../api'
import { removeBookCache } from '../offline'
import { showConfirm } from '../confirm'
import type { Book } from '../types'
import BookCover from './BookCover.vue'
import LibraryCache from './LibraryCache.vue'
import { books, load, loaded, loading, refreshing, loadError, progressInfo, session, updateShelf } from '../stores/library'

const props = defineProps<{ importMode: boolean }>()

const error = ref('')
const notice = ref('')
const removing = ref(false)
const managing = ref(false)
const selected = ref(new Set<string>())
const menu = ref('')
const cacheOpen = ref(false)
const query = ref('')
const group = ref('')
const sort = ref('recent')
const viewMode = ref<'grid' | 'list'>('grid')
const file = ref<File | null>(null)
const importing = ref(false)
const dragging = ref(false)
const imported = ref<Book | null>(null)

// 分页控制
const page = ref(1)
const pageSize = ref(5)

function cleanAuthor(author: string): string {
  if (!author) return '佚名'
  return author.replace(/^(作者|著者|编著|著)[:：\s]*/i, '').trim() || '佚名'
}

const groups = computed(() => [...new Set(books.value.map(b => b.group).filter(Boolean))])

const duplicates = computed(() => {
  const titles = new Set<string>()
  const repeated = new Set<string>()
  for (const book of books.value) {
    const title = book.title.trim()
    if (titles.has(title)) repeated.add(title)
    titles.add(title)
  }
  return repeated
})

const filtered = computed(() => {
  const list = books.value.filter(
    b => (!group.value || b.group === group.value) && `${b.title} ${b.author}`.toLowerCase().includes(query.value.toLowerCase())
  )
  if (sort.value === 'title') {
    return [...list].sort((a, b) => a.title.localeCompare(b.title, 'zh-CN'))
  }
  return list
})

const totalPages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize.value)))
const pagedBooks = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filtered.value.slice(start, start + pageSize.value)
})

watch([query, group, sort], () => {
  page.value = 1
})

const continuing = computed(() => books.value.find(b => b.progress))

watch(totalPages, count => { page.value = Math.min(page.value, count) })
watch(groups, list => { if (!list.includes(group.value)) group.value = '' })
watch(books, list => {
  const ids = new Set(list.map(b => b.id))
  selected.value.forEach(key => { if (!ids.has(key)) selected.value.delete(key) })
  if (!list.length) finishManaging()
})
watch([query, group, sort], finishManaging)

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
  cacheOpen.value = !props.importMode && new URLSearchParams(location.hash.split('?')[1]).get('cache') === '1'
  menu.value = ''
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

onMounted(() => {
  if (props.importMode) return
  syncCache()
  window.addEventListener('hashchange', syncCache)
  document.addEventListener('click', closeMenu)
  document.addEventListener('focusin', closeMenu)
  load()
})
onUnmounted(() => {
  cancelHold()
  window.removeEventListener('hashchange', syncCache)
  document.removeEventListener('click', closeMenu)
  document.removeEventListener('focusin', closeMenu)
})
</script>

<template>
  <header :class="['page-header', importMode ? 'import-header' : 'shelf-header']">
    <div>
      <h1>
        {{ importMode ? '导入书籍' : '我的书架' }}
        <span v-if="!importMode && loaded" class="count">{{ books.length }}</span>
      </h1>
      
    </div>
    <div class="header-actions">
      <a v-if="!importMode" class="button primary" href="#/import">
        <Plus :size="17" />导入书籍
      </a>
    </div>
  </header>

  <div v-if="error" class="error" role="alert">
    {{ error }} <button class="text-button" @click="error = ''">关闭</button>
  </div>
  <div v-if="!importMode && loadError" class="error" role="alert">
    {{ loadError }} <button class="text-button" @click="load(true)">重试</button>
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

  <!-- 正常书架页面 -->
  <template v-else>
    <div class="shelf-tools">
      <a class="button secondary small" href="#/library?cache=1" :aria-expanded="cacheOpen"><HardDrive :size="16" />本机缓存</a>
      <button v-if="books.length && !managing" class="button secondary small" @click="managing = true">批量管理</button>
    </div>
    <LibraryCache v-if="cacheOpen" />
    <!-- 续读卡片（增加章节名与明确进度表达，消除歧义） -->
    <section v-if="continuing && (!loading || books.length)" class="continue-card">
      <div class="continue-card-content">
        <span class="eyebrow">最近阅读</span>
        <h2><a :href="`#/book/${id(continuing.id)}`">{{ continuing.title }}</a></h2>
        <p class="continue-chapter-info">
          <span class="continue-author">{{ cleanAuthor(continuing.author) }}</span>
          <span class="dot">·</span>
          <span class="continue-chapter-title">{{ continuing.progress?.chapterTitle || '当前章节' }}</span>
          <span class="dot">·</span>
          <span class="continue-progress-val">{{ progressInfo(continuing).label }}</span>
        </p>
        <div class="continue-progress-bar-wrap">
          <div
            class="continue-progress-bar-fill"
            :style="{ width: `${progressInfo(continuing).percent}%` }"
            :title="progressInfo(continuing).label"
          ></div>
        </div>
        <div class="continue-action-row">
          <a class="button primary continue-action" :href="`#/read/${id(continuing.id)}`">
            <BookOpen :size="18" />继续阅读
          </a>
          <a class="button secondary" :href="`#/book/${id(continuing.id)}`">详情</a>
        </div>
      </div>
    </section>

    <!-- 工具栏：分组过滤、搜索、排序、视图切换 -->
    <div class="library-toolbar">
      <div class="tabs">
        <button :class="{ selected: !group }" @click="group = ''">全部</button>
        <button v-for="g in groups" :key="g" :class="{ selected: group === g }" @click="group = g">{{ g }}</button>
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
        <button class="icon-button" @click="load(true)" :disabled="loading || refreshing" aria-label="刷新书架" title="刷新书架">
          <RefreshCw :class="{ spin: refreshing }" :size="16" />
        </button>
      </div>
    </div>

    <div v-if="managing" class="shelf-tools selection-bar">
      <strong>已选 {{ selected.size }} 本</strong>
      <button class="button secondary small" :disabled="removing" @click="selectPage">{{ pagedBooks.every(b => selected.has(b.id)) ? '取消本页' : '全选本页' }}</button>
      <button class="button secondary small" :disabled="removing || !selected.size" @click="removeBooks(books.filter(b => selected.has(b.id)))"><Trash2 :size="15" />移除</button>
      <button class="text-button" :disabled="removing" @click="finishManaging">取消</button>
    </div>
    <div v-if="loading && !books.length" class="book-grid" aria-label="正在加载书架" aria-busy="true">
      <div v-for="n in 6" :key="n" class="skeleton-book">
        <div class="skeleton"></div>
        <span class="skeleton"></span>
      </div>
    </div>

    <!-- 空书架 -->
    <section v-else-if="!books.length && loaded" class="empty shelf-empty">
      <span class="round-icon"><Library :size="32" /></span>
      <h2>暂无书籍</h2>
      <div class="actions">
        <a class="button primary" href="#/import"><Plus :size="18" />导入书籍</a>
        <a class="button secondary" href="#/search">搜索书籍<ArrowUpRight :size="17" /></a>
      </div>
    </section>

    <!-- 筛选无匹配结果：联动搜索引导 -->
    <section v-else-if="!filtered.length && loaded" class="empty filter-empty">
      <Search :size="32" />
      <h2>未找到“{{ query }}”</h2>
      <div class="actions">
        <a class="button primary" :href="`#/search?q=${encodeURIComponent(query)}`">
          搜索《{{ query }}》<ArrowUpRight :size="17" />
        </a>
        <button class="button secondary" @click="query = ''; group = ''">清除筛选</button>
      </div>
    </section>

    <!-- 书籍列表展示区 -->
    <template v-else-if="filtered.length">
      <div :class="viewMode === 'grid' ? 'book-grid' : 'book-list'">
        <article v-for="(book, index) in pagedBooks" :key="book.id"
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
            <div class="shelf-progress">{{ progressInfo(book).label }}</div>
            <div v-if="book.progress" class="progress-track"><span :style="{ width: `${progressInfo(book).percent}%` }"></span></div>
          </div>
          <div class="shelf-menu" @keydown.esc="menu = ''">
            <button v-if="managing" class="icon-button" :aria-pressed="selected.has(book.id)" :aria-label="`选择 ${book.title}`" :disabled="removing">
              <CheckCircle2 v-if="selected.has(book.id)" :size="20" /><Circle v-else :size="20" />
            </button>
            <template v-else>
              <button class="icon-button" :aria-label="`更多操作 ${book.title}`" :aria-expanded="menu === book.id" @click="menu = menu === book.id ? '' : book.id"><Ellipsis :size="20" /></button>
              <div v-if="menu === book.id" class="shelf-options">
                <a :href="`#/read/${id(book.id)}`">{{ book.progress ? '继续阅读' : '立即阅读' }}</a>
                <a :href="`#/book/${id(book.id)}`">书籍详情与目录</a>
                <button @click="menu = ''; managing = true; toggle(book)">批量管理</button>
                <button :disabled="removing" @click="removeBooks([book])">从书架移除</button>
              </div>
            </template>
          </div>
        </article>
      </div>

      <!-- 书架分页栏 -->
      <div class="pagination-bar" v-if="filtered.length > 5">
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
            @click="page--"
          >
            <ChevronLeft :size="16" /> 上一页
          </button>
          <span class="pagination-current">{{ page }}</span>
          <button
            class="secondary pagination-btn"
            :disabled="page >= totalPages"
            @click="page++"
          >
            下一页 <ChevronRight :size="16" />
          </button>
        </div>
      </div>

      <footer class="shelf-footer">
        共 {{ filtered.length }} 本
      </footer>
    </template>
  </template>
</template>

<style scoped>
.shelf-tools { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; flex-wrap: wrap; }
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
.shelf-menu .icon-button { background: var(--surface); width: 36px; height: 36px; border-radius: 50%; }
.shelf-menu:has(.shelf-options) { z-index: 5; }
.shelf-options { position: absolute; right: 0; top: 100%; display: grid; width: 132px; padding: 4px; background: var(--surface); box-shadow: 0 6px 22px #0002; border: 1px solid var(--line); border-radius: 12px; }
.shelf-options > * { padding: 11px 8px; font-size: 13px; background: transparent; border: none; text-align: left; color: inherit; }
.shelf-options > *:hover { background: var(--line); }
.shelf-options button:last-child { color: var(--danger, #b94539); }
</style>
