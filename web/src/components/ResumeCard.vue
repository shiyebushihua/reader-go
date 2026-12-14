<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowRight, Bookmark, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { id } from '../api'
import { progressInfo } from '../stores/library'
import type { Book } from '../types'
import BookCover from './BookCover.vue'
const props = defineProps<{ recent: Book[] }>()
const cursor = ref(0)
const index = computed(() => Math.min(cursor.value, props.recent.length - 1))
const book = computed(() => props.recent[index.value])
const progress = computed(() => progressInfo(book.value))
function step(delta: number) {
  cursor.value = (index.value + delta + props.recent.length) % props.recent.length
}
</script>
<template>
  <section v-if="book" class="resume" aria-label="最近阅读">
    <header>
      <Bookmark :size="16" fill="currentColor"/>最近阅读
      <div v-if="recent.length > 1" class="resume-switch">
        <button aria-label="上一本" @click="step(-1)"><ChevronLeft :size="17"/></button>
        {{ index + 1 }} / {{ recent.length }}
        <button aria-label="下一本" @click="step(1)"><ChevronRight :size="17"/></button>
      </div>
    </header>
    <a class="resume-cover" :href="`#/book/${id(book.id)}`" tabindex="-1" aria-hidden="true">
      <BookCover :title="book.title" :kind="book.kind" />
    </a>
    <div class="resume-copy" aria-live="polite" aria-atomic="true">
      <h2><a :href="`#/book/${id(book.id)}`" :title="book.title">{{ book.title }}</a></h2>
      <p v-if="book.author && book.author !== '佚名'">{{ book.author }}</p>
      <p class="resume-chapter" :title="book.progress?.chapterTitle">{{ book.progress?.chapterTitle || '当前章节' }}</p>
    </div>
    <div class="resume-meter">
      <div class="continue-progress-val"><span v-for="label in progress.label.split(' · ')" :key="label">{{ label }}</span></div>
      <div class="resume-track"><i :style="{ width: `${progress.percent}%` }"/></div>
    </div>
    <div class="resume-actions">
      <a class="resume-detail" :href="`#/book/${id(book.id)}`">书籍详情</a>
      <a class="button primary" :href="`#/read/${id(book.id)}`">继续阅读 <ArrowRight :size="17"/></a>
    </div>
  </section>
</template>
<style scoped>
.resume {
  display: grid;
  grid-template-columns: 92px minmax(0,1fr) auto;
  grid-template-areas: 'cover head actions' 'cover copy actions' 'cover meter actions';
  gap: 12px 26px;
  align-items: center;
  padding: 24px 28px;
  margin: 0 0 24px;
  background: linear-gradient(115deg, var(--accent-light), var(--surface) 76%);
  border: 1px solid color-mix(in srgb, var(--accent) 15%, var(--surface));
  border-radius: 22px;
  box-shadow: var(--shadow-card);
}
header,.resume-switch,.resume-actions,.continue-progress-val { display:flex; align-items:center; gap:8px; }
header { grid-area:head; color:var(--accent); font-size:13px; font-weight:650; min-height:24px; }
.resume-switch { margin: -10px -10px -10px auto; color:var(--muted); font: 12px var(--font-sans); gap:0; }
.resume-switch button { padding:0; width:44px; border:0; background:transparent; box-shadow:none; color:inherit; }
.resume-switch button:hover { color:var(--accent); }
.resume-cover { grid-area:cover; }
.resume-cover :deep(.book-cover) { min-height:0; aspect-ratio:2/3; border-radius:4px 10px 10px 4px; padding:10px; gap:5px; }
.resume-cover :deep(.cover-kind-tag) { display:none; }
.resume-cover :deep(.cover-title) { font-size:14px; letter-spacing:1px; line-height:1.45; overflow-wrap:anywhere; }
.resume-copy { grid-area:copy; min-width:0; }
h2 { margin:0; font: 650 clamp(18px, 2vw, 24px)/1.4 var(--font-serif); }
h2 a { display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden; overflow-wrap:anywhere; }
p { margin:5px 0 0; color:var(--muted); font-size:13px; line-height:1.5; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.resume-chapter { color:var(--ink); font-size:14px; margin-top:8px; }
.resume-meter { grid-area:meter; }
.continue-progress-val { justify-content:space-between; color:var(--muted); font-size:12px; font-variant-numeric:tabular-nums; }
.continue-progress-val span:last-child { color:var(--accent); font-weight:600; }
.resume-track { margin-top:8px; height:5px; background:color-mix(in srgb,var(--accent) 13%,var(--surface)); border-radius:5px; overflow:hidden; }
.resume-track i { height:100%; display:block; border-radius:inherit; background:var(--accent); }
.resume-actions { grid-area:actions; flex-direction:column-reverse; gap:4px; }
.resume-actions .button { min-height:44px; }
.resume-detail { display:grid; place-items:center; color:var(--muted); min-height:44px; padding:0 12px; font-size:14px; }
.resume-detail:hover, h2 a:hover { color:var(--accent); }
@media(max-width:920px) {
  .resume { grid-template-columns:72px minmax(0,1fr); grid-template-areas:'head head' 'cover copy' 'meter meter' 'actions actions'; gap:16px; padding:18px; }
  .resume-actions { flex-direction:row; gap:14px; }
  .resume-actions .button { flex:1; padding-inline:10px; }
  .resume-detail { padding-inline:8px; }
}
</style>
