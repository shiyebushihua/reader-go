<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { id, message } from '../api'
import { showConfirm } from '../confirm'
import { getBook, getCachedChapterIds, openOfflineDB, removeBookCache } from '../offline'
import { books, loaded, session } from '../stores/library'
import type { Book } from '../types'

interface Entry { book: Book; count: number }
const entries = ref<Entry[]>([])
const total = computed(() => entries.value.reduce((sum, row) => sum + row.count, 0))
const scanning = ref(false)
const clearing = ref(false)
const status = ref('')
const error = ref('')
const revision = ref(0)

// Restrict the listing to this account's shelf. Never enumerate other users' local records.
watch([books, revision], async ([list], _, invalidate) => {
  let active = true
  invalidate(() => { active = false })
  entries.value = []
  scanning.value = true
  error.value = ''
  try {
    await openOfflineDB()
    const rows: Entry[] = []
    for (const book of list) {
      if (!active) return
      const [cached, ids] = await Promise.all([getBook(book.id), getCachedChapterIds(book.id)])
      if (cached || ids.size) rows.push({ book, count: ids.size })
    }
    if (active) entries.value = rows
  } catch (e) {
    if (active) error.value = `无法读取本机缓存：${message(e)}`
  } finally {
    if (active) scanning.value = false
  }
}, { immediate: true })

async function clear(rows: Entry[]) {
  if (clearing.value || !rows.length) return
  const epoch = session.value
  try {
    const name = rows.length === 1 ? `《${rows[0].book.title}》` : `这 ${rows.length} 本书`
    if (!await showConfirm({ title: '清理本机缓存', message: `清理${name}的本机资料、目录和正文？不会移除书架藏书或待同步进度。`, confirmText: '清理', cancelText: '取消', danger: true })) return
    if (epoch !== session.value) return
    clearing.value = true
    let failed = 0
    for (const { book } of rows) {
      if (epoch !== session.value) return
      try { await removeBookCache(book.id) } catch { failed++ }
    }
    status.value = `已清理 ${rows.length - failed} 本${failed ? `，${failed} 本清理失败，请重试` : ''}。`
    revision.value++
  } finally {
    clearing.value = false
  }
}
</script>

<template>
  <section class="panel shelf-cache" aria-label="本机缓存管理">
    <div class="cache-row">
      <h2>本机缓存</h2>
      <a class="text-button" href="#/library">收起</a>
    </div>
    <p>仅显示当前书架在此浏览器中的缓存。清理不会删除书籍或待同步进度。</p>
    <p v-if="status" role="status">{{ status }}</p>
    <p v-if="error" role="alert">{{ error }} <button class="text-button" @click="revision++">重试</button></p>
    <p v-else-if="scanning || !loaded">{{ loaded ? '正在统计…' : '等待加载书架…' }}</p>
    <p v-else-if="!entries.length">暂无本机缓存</p>
    <template v-else>
      <div class="cache-row">
        <strong>{{ entries.length }} 本 · 已缓存正文 {{ total }} 章</strong>
        <button class="button secondary small" :disabled="clearing" @click="clear(entries)">清理全部</button>
      </div>
      <div class="cache-list">
        <div v-for="row in entries" :key="row.book.id" class="cache-row">
          <a :href="`#/book/${id(row.book.id)}`">{{ row.book.title }} · {{ row.count }} / {{ row.book.chapterCount }} 章</a>
          <button class="text-button" :aria-label="`清理 ${row.book.title} 本机缓存`" :disabled="clearing" @click="clear([row])">清理</button>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.shelf-cache { margin-bottom: 18px; padding: 16px; font-size: 14px; }
.cache-list { max-height: 40vh; overflow: auto; }
.cache-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 44px; overflow-wrap: anywhere; }
.cache-list .cache-row { border-top: 1px solid var(--line); }
.cache-row button { flex-shrink: 0; }
</style>
