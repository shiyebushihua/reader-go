import { ref, shallowRef } from 'vue'
import { api, message } from '../api'
import type { Book } from '../types'
import { offlineOnly, cachedShelf } from '../offline'

// An empty response is also a usable snapshot. Share in-flight reads across remounts.
export const books = shallowRef<Book[]>([])
export const loaded = ref(false)
export const loading = ref(false)
export const refreshing = ref(false)
export const loadError = ref('')
export const session = ref(0)
let pending: Promise<void> | undefined
let freshUntil = 0

export function invalidateShelf() {
  freshUntil = 0
  invalidateRead()
}

function invalidateRead() {
  pending = undefined
  loading.value = refreshing.value = false
  loadError.value = ''
}

export function clearShelfCache() {
  session.value++
  invalidateShelf()
  books.value = []
  loaded.value = false
}

if (typeof window !== 'undefined') {
  window.addEventListener('session-expired', clearShelfCache)
  window.addEventListener('user-logged-out', clearShelfCache)
}

export function load(manual = false) {
  if (manual && loaded.value) refreshing.value = true
  if (pending) return pending
  if (!manual && loaded.value && Date.now() < freshUntil) return Promise.resolve()
  loading.value = !loaded.value
  loadError.value = ''
  const request = (offlineOnly.value ? cachedShelf() : api<Book[]>('/books')).then(list => {
    if (pending !== request) return
    books.value = list || []
    loaded.value = true
    freshUntil = Date.now() + 30_000
  }).catch(e => {
    if (pending !== request) return
    if (!loaded.value || manual || refreshing.value) {
      loadError.value = `${loaded.value ? '刷新失败，仍显示缓存' : '加载书架失败'}：${message(e)}`
    }
  }).finally(() => {
    if (pending !== request) return
    pending = undefined
    loading.value = refreshing.value = false
  })
  pending = request
  return request
}

export function updateShelf(epoch: number, bookId: string, added?: Book) {
  if (epoch !== session.value) return
  const retry = !!pending && !loaded.value
  invalidateRead()
  const rest = books.value.filter(b => b.id !== bookId)
  books.value = added ? [added, ...rest] : rest
  loaded.value = true
  if (retry) void load()
}

export function progressInfo(book: Book) {
  const progress = book.progress
  const position = Math.max(0, Math.min(1, progress?.position || 0))
  const index = progress?.chapterIndex
  const chapter = `本章 ${Math.round(position * 100)}%`
  if (index == null || !Number.isInteger(index) || index < 0 || index >= book.chapterCount || !(book.chapterCount > 0)) {
    return { label: progress ? chapter : '未读', percent: position * 100 }
  }
  const percent = (index + position) / book.chapterCount * 100
  return { label: `${chapter} · 全书约 ${Math.round(percent * 10) / 10}%`, percent }
}
