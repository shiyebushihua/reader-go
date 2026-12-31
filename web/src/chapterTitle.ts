const CHAPTER_SEGMENT_RE =
  /(?<=^|[\s\u3000卷集部篇])第\s*([零〇一二两三四五六七八九十百千万\d]+)\s*([章节回卷集部篇])((?:[（(][^）)\s]{1,8}[）)])?)(?:[\s\u3000]*[:：、.\-—]+[\s\u3000]*|[\s\u3000]*)(?=\S|$)/g

const CHAPTER_LABEL_RE =
  /(?:^|[\s\u3000卷集部篇])(第\s*[零〇一二两三四五六七八九十百千万\d]+\s*[章节回集部篇])/

/**
 * Ensures a single clean space between a Chinese chapter number marker (e.g. "第21章", "第一章")
 * and the chapter name (e.g. "第21章开启地狱之门" -> "第21章 开启地狱之门").
 */
export function formatChapterTitle(raw: string): string {
  if (!raw) return ''
  const trimmed = raw.trim()
  if (!trimmed) return ''
  return trimmed
    .replace(CHAPTER_SEGMENT_RE, (_match, num: string, unit: string, suffix: string, offset: number, full: string) => {
      const prefix = `第${num}${unit}${suffix || ''}`
      const rest = full.slice(offset + _match.length)
      return rest.length > 0 ? `${prefix} ` : prefix
    })
    .replace(/[ \t\u3000]{2,}/g, ' ')
    .trim()
}

/**
 * Extracts the canonical chapter number label (e.g. "第21章", "第二十一章") from a chapter title.
 * Returns empty string for non-numbered chapters like "序章", "楔子", "番外".
 */
export function extractChapterNumberLabel(title: string): string {
  if (!title) return ''
  const formatted = formatChapterTitle(title)
  const m = formatted.match(CHAPTER_LABEL_RE)
  return m ? m[1].replace(/\s+/g, '') : ''
}

/**
 * Builds the top reader eyebrow progress text so the displayed chapter label always matches
 * the chapter heading below (never showing a mismatched "第 22 章" above "第21章 ...").
 */
export function formatReaderChapterCounter(title: string, chapterIndex: number, totalChapters: number): string {
  const label = extractChapterNumberLabel(title)
  const hasPos = chapterIndex >= 0 && totalChapters > 0
  if (label && hasPos) {
    return `${label} · ${chapterIndex + 1} / ${totalChapters}`
  }
  if (label) {
    return label
  }
  if (hasPos) {
    return `目录 ${chapterIndex + 1} / ${totalChapters}`
  }
  return ''
}

/**
 * Normalizes a chapter title or first body line for duplicate-heading detection.
 */
export function normalizeChapterHeading(text: string): string {
  if (!text) return ''
  return text.replace(/[\s\u3000:：、.\-—]+/g, '')
}
