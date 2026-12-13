import { api, id } from '../../api'
import { getChapterContent, saveChapterContent } from '../../offline'
import type { Chapter, ChapterContent } from '../../types'
import type { Ref } from 'vue'

export function useChapterWindow(book: string, chapters: Ref<Chapter[]>, onCacheError: () => void) {
  const inflight = new Map<string, Promise<ChapterContent>>()
  let generation = 0
  function request(chapter: string) {
    let result = inflight.get(chapter)
    if (!result) {
      result = api<ChapterContent>(`/books/${id(book)}/chapters/${id(chapter)}`).then(data => {
        void saveChapterContent(book, chapter, data.title, data.content).catch(onCacheError)
        return data
      }).finally(() => inflight.delete(chapter))
      inflight.set(chapter, result)
    }
    return result
  }
  async function prefetchNextChapter(current: string) {
    const ticket = ++generation
    const connection = (navigator as Navigator & {connection?: {saveData?:boolean; effectiveType?:string; type?:string}}).connection
    if (!navigator.onLine || connection?.saveData || connection?.effectiveType?.includes('2g')) return
    const limit = connection?.type === 'cellular' || connection?.effectiveType === '3g' ? 1 : 2
    const index = chapters.value.findIndex(c => c.id === current)
    if (index < 0) return
    for (const next of chapters.value.slice(index + 1, index + 1 + limit)) {
      const cached = await getChapterContent(book, next.id)
      if (ticket !== generation || !navigator.onLine) return
      if (!cached) await request(next.id)
    }
  }
  return {request, prefetchNextChapter, invalidate: () => ++generation}
}
