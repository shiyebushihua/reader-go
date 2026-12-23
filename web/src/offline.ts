import { api, id } from './api'
import type { Book, Chapter, ChapterContent } from './types'
import { ref } from 'vue'
import { offlineOnly } from './api'
export { offlineOnly }

export const DB_NAME = 'reader_offline_v1'
export const DB_VERSION = 1

// Only plain JSON DTOs cross this boundary. Nested Vue proxies cannot be cloned by IDB.
function committed(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve()
    tx.onabort = () => reject(tx.error ?? new Error('本机存储事务已取消'))
  })
}

async function put(store: string, record: unknown) {
  const data = JSON.parse(JSON.stringify(record))
  const db = await openOfflineDB()
  const tx = db.transaction(store, 'readwrite')
  tx.objectStore(store).put(data)
  await committed(tx)
}

export interface CachedBookRecord extends Book {
  cachedAt?: number
}

export interface CachedChaptersRecord {
  bookId: string
  chapters: Chapter[]
  cachedAt?: number
}

export interface CachedChapterContent {
  key: string
  bookId: string
  chapterId: string
  title: string
  content: string
  cachedAt: number
}

export interface BatchProgress {
  current: number
  total: number
  chapterTitle: string
  percent: number
  status: 'caching' | 'completed' | 'cancelled' | 'error'
}

export interface BatchCacheOptions {
  bookId: string
  chapters: Chapter[]
  count?: number
  startIndex?: number
  concurrency?: number
  onProgress?: (progress: BatchProgress) => void
  signal?: AbortSignal
}

export interface BatchCacheResult {
  cached: number
  failed: number
  total: number
  cancelled: boolean
}

let dbInstance: IDBDatabase | null = null
const ownerKey = 'reader:offline-owner'
const owner = ref('')
function storedOwner() {
  try { return localStorage.getItem(ownerKey) || '' } catch { return '' }
}
function disconnect() {
  dbInstance?.close()
  dbInstance = null
  owner.value = ''
  offlineOnly.value = false
}
export function clearOffline() {
  const previous = owner.value || storedOwner()
  disconnect()
  try {
    localStorage.removeItem(ownerKey)
    if (previous) indexedDB.deleteDatabase(`${DB_NAME}:${previous}`)
  } catch { /* Storage may be disabled. */ }
}
export function bindOffline(userId: string) {
  if (storedOwner() && storedOwner() !== userId) clearOffline()
  owner.value = userId
  offlineOnly.value = false
  try { localStorage.setItem(ownerKey, userId) } catch { /* session only */ }
}
export function restoreOffline() {
  owner.value = storedOwner()
  offlineOnly.value = !!owner.value
  return owner.value
}
window.addEventListener('storage', e => {
  if ((!e.key || e.key === ownerKey) && owner.value && storedOwner() !== owner.value) {
    disconnect()
    location.reload()
  }
})
export async function cachedShelf(): Promise<Book[]> {
  const db = await openOfflineDB()
  return new Promise((resolve, reject) => {
    const request = db.transaction('books').objectStore('books').getAll()
    request.onsuccess = () => resolve(request.result.filter((b: Book) => !b.isPrivate).sort((a,b) => b.cachedAt - a.cachedAt))
    request.onerror = () => reject(request.error)
  })
}

export function openOfflineDB(): Promise<IDBDatabase> {
  if (typeof indexedDB === 'undefined') {
    return Promise.reject(new Error('IndexedDB is not available in current environment'))
  }
  if (dbInstance) {
    return Promise.resolve(dbInstance)
  }
  return new Promise((resolve, reject) => {
    const userId = owner.value
    if (!userId) return reject(new Error('本机缓存尚未绑定账号'))
    const request = indexedDB.open(`${DB_NAME}:${userId}`, DB_VERSION)
    request.onupgradeneeded = () => {
      const db = request.result
      if (!db.objectStoreNames.contains('books')) {
        db.createObjectStore('books', { keyPath: 'id' })
      }
      if (!db.objectStoreNames.contains('chapters')) {
        db.createObjectStore('chapters', { keyPath: 'bookId' })
      }
      if (!db.objectStoreNames.contains('chapter_contents')) {
        const store = db.createObjectStore('chapter_contents', { keyPath: 'key' })
        store.createIndex('bookId', 'bookId', { unique: false })
      }
    }
    request.onsuccess = () => {
      const db = request.result
      if (userId !== owner.value) {
        db.close()
        return reject(new Error('账号已切换'))
      }
      dbInstance = db
      db.onclose = () => { if (dbInstance === db) dbInstance = null }
      db.onversionchange = () => {
        db.close()
        if (dbInstance === db) dbInstance = null
      }
      resolve(db)
    }
    request.onerror = () => {
      reject(request.error)
    }
  })
}

export async function saveBook(book: Book): Promise<void> {
  await put('books', { ...book, cachedAt: Date.now() })
}

export async function getBook(bookId: string): Promise<Book | null> {
  try {
    const db = await openOfflineDB()
    return await new Promise<Book | null>((resolve, reject) => {
      const tx = db.transaction('books', 'readonly')
      const store = tx.objectStore('books')
      const req = store.get(bookId)
      req.onsuccess = () => resolve(req.result || null)
      req.onerror = () => reject(req.error)
    })
  } catch {
    return null
  }
}

export async function saveChapters(bookId: string, chapters: Chapter[]): Promise<void> {
  await put('chapters', { bookId, chapters, cachedAt: Date.now() })
}

export async function getChapters(bookId: string): Promise<Chapter[] | null> {
  try {
    const db = await openOfflineDB()
    return await new Promise<Chapter[] | null>((resolve, reject) => {
      const tx = db.transaction('chapters', 'readonly')
      const store = tx.objectStore('chapters')
      const req = store.get(bookId)
      req.onsuccess = () => resolve(req.result ? req.result.chapters : null)
      req.onerror = () => reject(req.error)
    })
  } catch {
    return null
  }
}

export async function saveChapterContent(
  bookId: string,
  chapterId: string,
  title: string,
  content: string
): Promise<void> {
  await put('chapter_contents', {
      key: `${bookId}:${chapterId}`,
      bookId,
      chapterId,
      title,
      content,
      cachedAt: Date.now()
  })
}

export async function getChapterContent(
  bookId: string,
  chapterId: string
): Promise<CachedChapterContent | null> {
  try {
    const db = await openOfflineDB()
    return await new Promise<CachedChapterContent | null>((resolve, reject) => {
      const tx = db.transaction('chapter_contents', 'readonly')
      const store = tx.objectStore('chapter_contents')
      const req = store.get(`${bookId}:${chapterId}`)
      req.onsuccess = () => resolve(req.result || null)
      req.onerror = () => reject(req.error)
    })
  } catch {
    return null
  }
}

export async function getCachedChapterIds(bookId: string): Promise<Set<string>> {
  try {
    const db = await openOfflineDB()
    return await new Promise<Set<string>>((resolve, reject) => {
      const tx = db.transaction('chapter_contents', 'readonly')
      const store = tx.objectStore('chapter_contents')
      const index = store.index('bookId')
      const req = index.getAllKeys(IDBKeyRange.only(bookId))
      const prefix = `${bookId}:`
      req.onsuccess = () => {
        const set = new Set<string>()
        if (Array.isArray(req.result)) {
          for (const key of req.result) {
            if (typeof key === 'string' && key.startsWith(prefix)) {
              set.add(key.slice(prefix.length))
            }
          }
        }
        resolve(set)
      }
      req.onerror = () => reject(req.error)
    })
  } catch {
    return new Set<string>()
  }
}

export async function removeBookCache(bookId: string): Promise<void> {
    const db = await openOfflineDB()
    const tx = db.transaction(['books', 'chapters', 'chapter_contents'], 'readwrite')
    tx.objectStore('books').delete(bookId)
    tx.objectStore('chapters').delete(bookId)
    const contentStore = tx.objectStore('chapter_contents')
    const index = contentStore.index('bookId')
    const req = index.getAllKeys(IDBKeyRange.only(bookId))
    req.onsuccess = () => {
      if (Array.isArray(req.result)) {
        for (const key of req.result) {
          contentStore.delete(key)
        }
      }
    }
    await committed(tx)
}

const DEFAULT_CACHE_CONCURRENCY = 6
const MAX_CACHE_CONCURRENCY = 12

function sleepAbortable(ms: number, signal?: AbortSignal): Promise<void> {
  if (signal?.aborted) return Promise.resolve()
  return new Promise((resolve) => {
    const onAbort = () => {
      clearTimeout(timer)
      resolve()
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}

export async function batchCacheChapters({
  bookId,
  chapters,
  count,
  startIndex = 0,
  concurrency = DEFAULT_CACHE_CONCURRENCY,
  onProgress,
  signal
}: BatchCacheOptions): Promise<BatchCacheResult> {
  const start = Math.max(0, startIndex)
  let target = chapters.slice(start)
  if (count !== undefined && count > 0) {
    target = target.slice(0, count)
  }
  const total = target.length
  if (total === 0) {
    onProgress?.({
      current: 0,
      total: 0,
      chapterTitle: '',
      percent: 100,
      status: 'completed'
    })
    return { cached: 0, failed: 0, total: 0, cancelled: false }
  }

  const cachedSet = await getCachedChapterIds(bookId)
  const pending: Chapter[] = []
  let processed = 0
  let lastSkippedTitle = ''
  for (const ch of target) {
    if (cachedSet.has(ch.id)) {
      processed++
      lastSkippedTitle = ch.title
    } else {
      pending.push(ch)
    }
  }

  if (processed > 0) {
    onProgress?.({
      current: processed,
      total,
      chapterTitle: lastSkippedTitle,
      percent: Math.round((processed / total) * 100),
      status: pending.length === 0 ? 'completed' : 'caching'
    })
  }

  if (pending.length === 0) {
    return { cached: 0, failed: 0, total, cancelled: false }
  }

  let newlyCached = 0
  let failed = 0
  let cursor = 0
  let lastTitle = lastSkippedTitle
  const normalizedConcurrency = Number.isFinite(concurrency) ? Math.floor(concurrency) : DEFAULT_CACHE_CONCURRENCY
  const workerCount = Math.min(Math.max(1, Math.min(MAX_CACHE_CONCURRENCY, normalizedConcurrency)), pending.length)

  const fetchWithRetry = async (ch: Chapter): Promise<ChapterContent | null> => {
    for (let attempt = 0; attempt < 2; attempt++) {
      if (signal?.aborted) return null
      try {
        return await api<ChapterContent>(
          `/books/${id(bookId)}/chapters/${id(ch.id)}?prefetch=0`,
          'GET',
          undefined,
          undefined,
          signal
        )
      } catch {
        if (signal?.aborted) return null
        if (attempt === 0) {
          await sleepAbortable(150, signal)
        }
      }
    }
    return null
  }

  const worker = async () => {
    while (true) {
      if (signal?.aborted) return
      const idx = cursor++
      if (idx >= pending.length) return
      const ch = pending[idx]
      const res = await fetchWithRetry(ch)
      if (signal?.aborted) return
      if (res && res.content !== undefined) {
        try {
          await saveChapterContent(bookId, ch.id, res.title || ch.title, res.content)
          cachedSet.add(ch.id)
          newlyCached++
        } catch {
          failed++
        }
      } else {
        failed++
      }
      processed++
      lastTitle = ch.title
      onProgress?.({
        current: processed,
        total,
        chapterTitle: ch.title,
        percent: Math.round((processed / total) * 100),
        status: processed === total ? 'completed' : 'caching'
      })
    }
  }

  await Promise.all(Array.from({ length: workerCount }, () => worker()))

  if (signal?.aborted) {
    onProgress?.({
      current: processed,
      total,
      chapterTitle: lastTitle,
      percent: Math.round((processed / total) * 100),
      status: 'cancelled'
    })
    return { cached: newlyCached, failed, total, cancelled: true }
  }

  return { cached: newlyCached, failed, total, cancelled: false }
}
