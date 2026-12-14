import { reactive, ref } from 'vue'

type Settings = { mode: 'system' | 'light' | 'dark' | 'schedule'; start: string; end: string }
export const dark = ref(document.documentElement.dataset.appearance === 'dark')
export const appearance = reactive<Settings>({ mode: 'system', start: '21:00', end: '07:00' })
window.addEventListener('appearance-change', event => {
  const detail = (event as CustomEvent<Settings & { dark: boolean }>).detail
  dark.value = detail.dark
  const { mode, start, end } = detail
  Object.assign(appearance, { mode, start, end })
})
window.dispatchEvent(new Event('appearance-ready'))
export function setAppearance(patch: Partial<Settings>) {
  window.dispatchEvent(new CustomEvent('appearance-set', { detail: { ...appearance, ...patch } }))
}
