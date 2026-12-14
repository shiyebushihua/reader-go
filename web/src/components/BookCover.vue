<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{title:string;kind?:string;index?:number}>()
const palette = computed(() => Array.from(props.title).reduce((n, char) => (n * 31 + char.charCodeAt(0)) >>> 0, 0) % 5)
</script>
<template><div :class="['book-cover',`cover-${palette}`]"><span class="cover-kind-tag">{{kind==='online'?'网络':'本地'}}</span><strong class="cover-title">{{title}}</strong><span class="cover-accent-line"></span></div></template>
