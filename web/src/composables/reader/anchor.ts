// Anchor the first visible character, not just the scroll-height ratio. The
// fingerprint prevents applying an offset to changed or re-purified text.
export interface Anchor { paragraph: number; offset: number; sample: string; top: number }

export function capture(el: HTMLElement): Anchor | undefined {
  const box = el.getBoundingClientRect()
  const doc = document as Document & { caretRangeFromPoint?: (x: number, y: number) => Range | null }
  for (let y = box.top + 6; y < box.top + Math.min(110, box.height); y += 12) {
    const x = box.left + box.width / 2
    const node = doc.caretRangeFromPoint?.(x, y)
    const text = node?.startContainer
    const p = text?.parentElement
    if (!node || !text || !p?.matches('.chapter-paragraph') || !el.contains(p) || text.nodeType !== Node.TEXT_NODE) continue
    const offset = Math.min(node.startOffset, (text.textContent?.length ?? 0) - 1)
    if (offset < 0) continue
    node.setStart(text, offset)
    node.setEnd(text, offset + 1)
    return { paragraph: Number(p.dataset.paragraph), offset, sample: text.textContent!.slice(offset, offset + 12), top: node.getBoundingClientRect().top - box.top }
  }
  // Settings overlays intercept caret hit tests. Find the first visible text
  // directly in layout order without hiding the overlay or moving focus.
  const slide = el.classList.contains('mode-slide')
  const paragraphs = el.querySelectorAll<HTMLElement>('.chapter-paragraph')
  const before = (rect: DOMRect) => slide ? rect.right <= box.left : rect.bottom <= box.top + 6
  function firstVisible(length: number, rect: (index: number) => DOMRect) {
    let lo = 0, hi = length
    while (lo < hi) {
      const mid = (lo + hi) >>> 1
      if (before(rect(mid))) lo = mid + 1
      else hi = mid
    }
    return lo
  }
  const p = paragraphs[firstVisible(paragraphs.length, i => paragraphs[i].getBoundingClientRect())]
  const text = p?.firstChild
  if (!text || text.nodeType !== Node.TEXT_NODE || !text.textContent) return
  const range = document.createRange()
  const bounds = (i: number) => {
    range.setStart(text, i)
    range.setEnd(text, i + 1)
    return range.getBoundingClientRect()
  }
  const offset = firstVisible(text.textContent.length, bounds)
  if (offset >= text.textContent.length) return
  const rect = bounds(offset)
  if (rect.left >= box.right || rect.top >= box.bottom) return
  return { paragraph: Number(p.dataset.paragraph), offset, sample: text.textContent.slice(offset, offset + 12), top: rect.top - box.top }
}

export function anchorTarget(el: HTMLElement, anchor: Anchor, slide: boolean) {
  const text = el.querySelector(`[data-paragraph="${anchor.paragraph}"]`)?.firstChild
  if (!text || text.nodeType !== Node.TEXT_NODE || text.textContent?.slice(anchor.offset, anchor.offset + 12) !== anchor.sample) return
  const range = document.createRange()
  range.setStart(text, anchor.offset)
  range.setEnd(text, anchor.offset + 1)
  const rect = range.getBoundingClientRect()
  const box = el.getBoundingClientRect()
  return slide ? Math.floor((el.scrollLeft + rect.left - box.left) / el.clientWidth) : el.scrollTop + rect.top - box.top - anchor.top
}
