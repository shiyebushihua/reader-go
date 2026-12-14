<script setup lang="ts">
import { Moon, Sun, Clock3, Monitor } from 'lucide-vue-next'
import { appearance, dark, setAppearance } from '../appearance'
defineProps<{ expanded?: boolean }>()
const options = [
  { mode: 'system', label: '跟随系统', icon: Monitor },
  { mode: 'light', label: '日间', icon: Sun },
  { mode: 'dark', label: '夜间', icon: Moon },
  { mode: 'schedule', label: '定时', icon: Clock3 },
] as const
function changeTime(which: 'start' | 'end', e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.value) input.value = appearance[which]
  else setAppearance({ [which]: input.value })
}
</script>
<template>
  <button v-if="!expanded" type="button" class="appearance-switch" :aria-label="dark ? '切换到日间模式' : '切换到夜间模式'"
    :title="dark ? '切换到日间模式' : '切换到夜间模式'" @click="setAppearance({mode: dark ? 'light' : 'dark'})">
    <Sun v-if="dark" :size="19"/><Moon v-else :size="19"/>
  </button>
  <section v-else class="appearance-panel" aria-label="外观设置">
    <strong>外观</strong>
    <div class="appearance-options">
      <button v-for="item in options" :key="item.mode" type="button" :aria-pressed="appearance.mode === item.mode" @click="setAppearance({mode: item.mode})">
        <component :is="item.icon" :size="18"/>{{ item.label }}
      </button>
    </div>
    <template v-if="appearance.mode === 'schedule'">
      <div class="night-hours">
        <label>夜间开始<input type="time" :value="appearance.start" @change="changeTime('start', $event)"/></label>
        <label>日间开始<input type="time" :value="appearance.end" @change="changeTime('end', $event)"/></label>
      </div>
      <small v-if="appearance.start === appearance.end" role="alert">起止时间相同，当前全天为日间模式。</small>
    </template>
  </section>
</template>
