import { ref, watch } from 'vue'
import { session } from './library'

// Keep browsing state in memory only. Never restore a different account's search or position.
export const query = ref(''), group = ref(''), sort = ref('recent'), status = ref('')
export const viewMode = ref<'grid' | 'list'>('grid')
export const density = ref('standard')
export const page = ref(1), pageSize = ref(12), continuous = ref(true)
export const anchor = { id: '', offset: 0, y: 0 }
watch(session, () => {
  query.value = group.value = status.value = ''
  sort.value = 'recent'
  viewMode.value = 'grid'
  density.value = 'standard'
  page.value = 1
  pageSize.value = 12
  continuous.value = true
  Object.assign(anchor, { id: '', offset: 0, y: 0 })
}, { flush: 'sync' })
