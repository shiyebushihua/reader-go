import { api, id, ApiError } from './api'
import type { Progress } from './types'
import { getBook, saveBook } from './offline'

// A small synchronous journal survives pagehide, even when IndexedDB is busy.
// Keep the original revision until the server acknowledges this precise snapshot.
const prefix = (user: string) => `reader:pending:${id(user)}:`
const key = (user: string, book: string) => prefix(user) + id(book)
const flights = new Map<string, Promise<Progress>>()

export function pending(user: string, book: string): Progress | null {
  try {
    const p = JSON.parse(localStorage.getItem(key(user, book)) ?? 'null')
    if (typeof p?.chapterId === 'string' && Number.isInteger(p.version) && Number.isFinite(p.position)) return p
  } catch { /* Browser storage may be disabled. */ }
  return null
}
export function stage(user: string, book: string, value: Progress): boolean {
  try {
    localStorage.setItem(key(user, book), JSON.stringify(value))
    return true
  } catch { return false }
}
export function discard(user: string, book: string) {
  localStorage.removeItem(key(user, book))
}
export function samePosition(a: Progress, b: Progress) {
  return a.chapterId === b.chapterId && Math.abs(a.position - b.position) < 0.0001
}
export function uploading(user: string, book: string) {
  return flights.get(key(user, book))
}
export function upload(user: string, book: string, snapshot: Progress) {
  const k = key(user, book)
  const running = flights.get(k)
  if (running) return running
  const work = (async () => {
    const path = `/books/${id(book)}/progress`
    let saved: Progress
    try {
      saved = await api<Progress>(path, 'PUT', snapshot)
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 409)) throw e
      // An earlier PUT may have succeeded just before a connection dropped.
      saved = await api<Progress>(path)
      if (!samePosition(saved, snapshot)) throw e
    }
    const queued = pending(user, book)
    if (queued?.version === snapshot.version) {
      if (samePosition(queued, snapshot)) discard(user, book)
      else stage(user, book, { ...queued, version: saved.version })
    }
    return saved
  })().finally(() => flights.delete(k))
  flights.set(k, work)
  return work
}

export async function flushPending(user: string) {
  if (!user || !navigator.onLine) return
  let keys: string[]
  try { keys = Object.keys(localStorage).filter(k => k.startsWith(prefix(user))) } catch { return }
  for (const k of keys) {
    if (location.hash.startsWith('#/read/')) break
    const book = decodeURIComponent(k.slice(prefix(user).length))
    const snapshot = pending(user, book)
    if (!snapshot) continue
    try {
      const saved = await upload(user, book, snapshot)
      const cached = await getBook(book)
      if (cached && (cached.progress?.version ?? 0) < saved.version) await saveBook({ ...cached, progress: saved })
    } catch (e) {
      if (e instanceof ApiError && (e.status === 401 || e.status === 0)) break
      // Keep conflicting edits for explicit resolution in the reader.
    }
  }
}
