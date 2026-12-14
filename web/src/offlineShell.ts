import { ref } from 'vue'
export const shellStatus = ref('')
export const updateReady = ref(false)
let registration: ServiceWorkerRegistration | undefined
function unavailable() {
  shellStatus.value = '离线启动未就绪，请使用 HTTPS 或 localhost 并检查存储空间。'
}
async function install() {
  if (!('serviceWorker' in navigator)) return unavailable()
  registration = await navigator.serviceWorker.register('./sw.js', { updateViaCache: 'none' })
  const reg = registration
  function check() {
    updateReady.value = !!reg.waiting && !!navigator.serviceWorker.controller
  }
  function observe() {
    const worker = reg.installing
    worker?.addEventListener('statechange', () => {
      if (worker.state === 'redundant' && !reg.active) unavailable()
      check()
    })
    check()
  }
  reg.addEventListener('updatefound', observe)
  observe()
}
export function applyUpdate() {
  if (!registration?.waiting) return location.reload()
  navigator.serviceWorker.addEventListener('controllerchange', () => location.reload(), { once:true })
  registration.waiting.postMessage('activate')
}
if (import.meta.env.PROD) void install().catch(unavailable)
