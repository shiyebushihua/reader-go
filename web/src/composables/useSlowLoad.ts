import { ref, watch } from 'vue'

// Fast cache hits should not paint a transient loading message.
export function useSlowLoad(busy: () => boolean) {
  const slow = ref(false)
  watch(busy, (pending, _, cleanup) => {
    slow.value = false
    if (!pending) return
    const timer = setTimeout(() => { slow.value = true }, 250)
    cleanup(() => clearTimeout(timer))
  }, { immediate: true })
  return slow
}
