import { computed, nextTick, ref, watch, type Ref } from 'vue'
import { confirmState } from '../../confirm'

const interactive = 'button,a,input,textarea,select,label,summary,[contenteditable],[role="button"],[role="slider"],[role="link"],[role="textbox"],[role="switch"]'
export function isControl(target: EventTarget | null) {
  return target instanceof Element && !!target.closest(interactive)
}

export function useReaderFocus(scroller: Ref<HTMLElement | null>, controls: Ref<boolean>, panel: Ref<string>, cache: Ref<boolean>, source: Ref<boolean>) {
  const reader = ref<HTMLElement | null>(null)
  const overlay = computed(() => cache.value ? 'cache' : source.value ? 'source' : panel.value)
  let opener: HTMLElement | null = null
  const focus = (node?: HTMLElement | null) => node?.focus({ preventScroll: true })
  const dialog = () => reader.value?.querySelector<HTMLElement>('.reader-drawer,.modal-card')
  const items = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLElement>('button:enabled,a[href],input:enabled,select:enabled,textarea:enabled,[tabindex="0"]')).filter(n => n.tabIndex >= 0 && n.getClientRects().length && !n.closest('[inert]'))

  watch(overlay, async (current, previous) => {
    if (current && !previous) opener = document.activeElement as HTMLElement | null
    await nextTick()
    if (!reader.value || current !== overlay.value || confirmState.value.visible) return
    const box = dialog()
    if (current && box) {
      if (current === 'source') {
        box.setAttribute('role', 'dialog')
        box.setAttribute('aria-modal', 'true')
        box.setAttribute('aria-label', '换源')
      }
      focus(items(box)[0] || box)
    } else if (!current) {
      focus(opener && reader.value.contains(opener) && opener.getClientRects().length && !opener.matches(':disabled') ? opener : scroller.value)
      opener = null
    }
  })

  watch(controls, visible => {
    if (!visible && document.activeElement?.closest('.reader-floating-header,.reader-floating-footer')) focus(scroller.value)
  })

  function handleOverlay(e: KeyboardEvent) {
    if (confirmState.value.visible || e.defaultPrevented || e.isComposing || e.altKey || e.ctrlKey || e.metaKey) return true
    if (e.key === 'Escape') {
      if (e.repeat) return true
      if (cache.value) cache.value = false
      else if (source.value) source.value = false
      else if (panel.value) panel.value = ''
      else if (!document.fullscreenElement) {
        controls.value = !controls.value
        if (controls.value) void nextTick(() => focus(reader.value?.querySelector('.reader-header-back')))
      }
      return true
    }
    if (!overlay.value) return false
    const box = dialog()
    if (e.key === 'Tab' && box) {
      const list = items(box)
      const first = list[0], last = list[list.length - 1]
      if (!box.contains(document.activeElement) || document.activeElement === box || document.activeElement === (e.shiftKey ? first : last)) {
        e.preventDefault()
        ;(e.shiftKey ? last : first)?.focus()
      }
    }
    return true
  }
  return { reader, overlay, handleOverlay }
}
