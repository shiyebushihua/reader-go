import { ref, shallowRef } from 'vue'
import { api, ApiError, message } from '../api'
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

// Private shelf (vault) state — kept strictly in memory and wiped on lock/logout.
export const vaultMode = ref(false)
export const vaultUnlocked = ref(false)
export const privateBooks = shallowRef<Book[]>([])
export const privateLoaded = ref(false)
export const privateLoading = ref(false)
export const privateLoadError = ref('')
let privatePending: Promise<void> | undefined

export function invalidateShelf() {
  freshUntil = 0
  invalidateRead()
}

function invalidateRead() {
  pending = undefined
  loading.value = refreshing.value = false
  loadError.value = ''
}

export function resetVaultState() {
  privatePending = undefined
  vaultMode.value = false
  vaultUnlocked.value = false
  privateBooks.value = []
  privateLoaded.value = false
  privateLoading.value = false
  privateLoadError.value = ''
}

export function clearShelfCache() {
  session.value++
  invalidateShelf()
  resetVaultState()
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

export function loadPrivate(manual = false) {
  if (offlineOnly.value) {
    resetVaultState()
    return Promise.resolve()
  }
  if (manual && privateLoaded.value) refreshing.value = true
  if (privatePending) return privatePending
  privateLoading.value = !privateLoaded.value
  privateLoadError.value = ''
  const request = api<Book[]>('/books?scope=private').then(list => {
    if (privatePending !== request) return
    privateBooks.value = list || []
    privateLoaded.value = true
    vaultUnlocked.value = true
  }).catch(e => {
    if (privatePending !== request) return
    if (e instanceof ApiError && e.code === 'VAULT_LOCKED') {
      resetVaultState()
      return
    }
    privateLoadError.value = `加载隐私空间失败：${message(e)}`
  }).finally(() => {
    if (privatePending !== request) return
    privatePending = undefined
    privateLoading.value = refreshing.value = false
  })
  privatePending = request
  return request
}

export function updateShelf(epoch: number, bookId: string, added?: Book) {
  if (epoch !== session.value) return
  if (added?.isPrivate) {
    privatePending = undefined
    privateBooks.value = [added, ...privateBooks.value.filter(b => b.id !== bookId)]
    books.value = books.value.filter(b => b.id !== bookId)
    return
  }
  const retry = !!pending && !loaded.value
  invalidateRead()
  const rest = books.value.filter(b => b.id !== bookId)
  books.value = added ? [added, ...rest] : rest
  privateBooks.value = privateBooks.value.filter(b => b.id !== bookId)
  loaded.value = true
  if (retry) void load()
}

export function moveBookPrivacyInStore(epoch: number, book: Book, toPrivate: boolean) {
  if (epoch !== session.value) return
  const updated: Book = { ...book, isPrivate: toPrivate }
  if (toPrivate) {
    books.value = books.value.filter(b => b.id !== book.id)
    if (vaultUnlocked.value) {
      privateBooks.value = [updated, ...privateBooks.value.filter(b => b.id !== book.id)]
    }
  } else {
    privateBooks.value = privateBooks.value.filter(b => b.id !== book.id)
    books.value = [updated, ...books.value.filter(b => b.id !== book.id)]
  }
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
