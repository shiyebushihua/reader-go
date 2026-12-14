<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { Bell, RefreshCw, ExternalLink, Copy, Check, X, CheckCircle2, Sparkles } from 'lucide-vue-next'
import type { SystemUpdateInfo } from '../types'

const props = defineProps<{
  appVersion: string
  info: SystemUpdateInfo | null
  checking: boolean
  dismissedVersion: string
  isAdmin?: boolean
}>()

const emit = defineEmits<{
  refresh: []
  dismiss: [version: string]
}>()

const open = ref(false)
const copied = ref(false)

const currentVer = computed(() => props.info?.currentVersion || props.appVersion)
const latestVer = computed(() => props.info?.latestVersion || '')
const hasUpdate = computed(() => Boolean(props.info?.hasUpdate && latestVer.value))
const showDot = computed(() => hasUpdate.value && props.dismissedVersion !== latestVer.value)

const pullCmd = computed(() => {
  const tag = latestVer.value || currentVer.value
  return `docker pull ghcr.io/shiyebushihua/reader-go:${tag}`
})

const mirrorPullCmd = computed(() => {
  const tag = latestVer.value || currentVer.value
  return `docker pull ghcr.1ms.run/shiyebushihua/reader-go:${tag}`
})

const checkedLabel = computed(() => {
  if (!props.info?.checkedAt) return ''
  try {
    const d = new Date(props.info.checkedAt)
    const hh = String(d.getHours()).padStart(2, '0')
    const mm = String(d.getMinutes()).padStart(2, '0')
    return `${hh}:${mm} 已检查`
  } catch {
    return ''
  }
})

const publishedLabel = computed(() => {
  if (!props.info?.publishedAt) return ''
  try {
    const d = new Date(props.info.publishedAt)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  } catch {
    return ''
  }
})

function toggle() {
  open.value = !open.value
  if (open.value && !props.info && !props.checking) {
    emit('refresh')
  }
}

function close() {
  open.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && open.value) close()
}

async function copyCmd(cmd: string) {
  try {
    await navigator.clipboard.writeText(cmd)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    /* ignore clipboard permission issues */
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <button
    type="button"
    class="update-bell-btn"
    :aria-label="showDot ? `发现新版本 v${latestVer}，点击查看更新` : '版本与更新通知'"
    :title="showDot ? `发现新版本 v${latestVer}` : '版本通知'"
    :aria-expanded="open"
    @click.stop="toggle"
  >
    <Bell :size="18" aria-hidden="true" />
    <span v-if="showDot" class="update-bell-dot" aria-hidden="true" />
  </button>

  <Teleport to="body">
    <div v-if="open" class="update-backdrop" role="presentation" @click.self="close">
      <section class="update-dialog" role="dialog" aria-modal="true" aria-label="版本更新通知">
        <header class="update-dialog-head">
          <div class="update-dialog-title">
            <Bell :size="17" />
            <strong>版本通知</strong>
          </div>
          <button type="button" class="update-close-btn" aria-label="关闭通知" @click="close">
            <X :size="17" />
          </button>
        </header>

        <div class="update-dialog-body">
          <div v-if="info?.disabled" class="update-status-card">
            <CheckCircle2 :size="18" class="update-icon-muted" />
            <div>
              <p class="update-status-title">已关闭自动版本检查</p>
              <p class="update-status-desc">当前运行版本 v{{ currentVer }}</p>
            </div>
          </div>

          <div v-else-if="hasUpdate" class="update-status-card is-new">
            <Sparkles :size="18" class="update-icon-accent" />
            <div class="update-status-content">
              <p class="update-status-title">发现新版本 v{{ latestVer }}</p>
              <p class="update-status-desc">
                当前版本 v{{ currentVer }} → 仓库最新 v{{ latestVer }}
                <template v-if="publishedLabel"> · {{ publishedLabel }}</template>
              </p>
            </div>
          </div>

          <div v-else class="update-status-card">
            <CheckCircle2 :size="18" class="update-icon-ok" />
            <div class="update-status-content">
              <p class="update-status-title">当前已是最新版本</p>
              <p class="update-status-desc">
                当前运行 v{{ currentVer }}
                <template v-if="latestVer"> · 仓库最新 v{{ latestVer }}</template>
              </p>
            </div>
          </div>

          <p v-if="info?.error" class="update-hint-error">{{ info.error }}</p>

          <div v-if="hasUpdate && info?.releaseNotes" class="update-notes">
            <div class="update-section-label">更新说明</div>
            <pre class="update-notes-text">{{ info.releaseNotes }}</pre>
          </div>

          <div v-if="hasUpdate && isAdmin" class="update-cmd-box">
            <div class="update-section-label">Docker 镜像拉取（多架构）</div>
            <div class="update-cmd-row">
              <code>{{ pullCmd }}</code>
              <button type="button" class="update-copy-btn" @click="copyCmd(pullCmd)">
                <Check v-if="copied" :size="14" />
                <Copy v-else :size="14" />
              </button>
            </div>
            <div class="update-cmd-row">
              <code>{{ mirrorPullCmd }}</code>
              <button type="button" class="update-copy-btn" @click="copyCmd(mirrorPullCmd)">
                <Copy :size="14" />
              </button>
            </div>
          </div>
        </div>

        <footer class="update-dialog-foot">
          <button
            type="button"
            class="update-action-btn"
            :disabled="checking"
            @click="emit('refresh')"
          >
            <RefreshCw :size="14" :class="{ spin: checking }" />
            <span>{{ checking ? '检查中…' : checkedLabel || '检查更新' }}</span>
          </button>

          <div class="update-foot-right">
            <button
              v-if="showDot"
              type="button"
              class="update-action-btn"
              @click="emit('dismiss', latestVer)"
            >
              忽略红点
            </button>
            <a
              v-if="info?.releaseUrl"
              :href="info.releaseUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="update-primary-link"
            >
              <span>查看 Release</span>
              <ExternalLink :size="13" />
            </a>
          </div>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.update-bell-btn {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  padding: 0;
  border-radius: 10px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}

.update-bell-btn:hover,
.update-bell-btn:focus-visible {
  color: var(--ink);
  background: var(--accent-light);
  outline: none;
}

.update-bell-dot {
  position: absolute;
  top: 6px;
  right: 6px;
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: #ef4444;
  box-shadow: 0 0 0 2px var(--surface);
  pointer-events: none;
}

.update-backdrop {
  position: fixed;
  inset: 0;
  z-index: 220;
  background: rgba(15, 23, 42, 0.42);
  backdrop-filter: blur(3px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.update-dialog {
  width: min(440px, 100%);
  max-height: min(82vh, 560px);
  display: flex;
  flex-direction: column;
  border-radius: 16px;
  border: 1px solid var(--line);
  background: var(--surface);
  color: var(--ink);
  box-shadow: var(--shadow-modal);
  overflow: hidden;
}

.update-dialog-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  border-bottom: 1px solid var(--line);
}

.update-dialog-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
}

.update-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
}

.update-close-btn:hover {
  color: var(--ink);
  background: var(--accent-light);
}

.update-dialog-body {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow-y: auto;
}

.update-status-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--paper);
}

.update-status-card.is-new {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--line));
  background: var(--accent-light);
}

.update-status-content {
  min-width: 0;
  flex: 1;
}

.update-status-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.35;
}

.update-status-desc {
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--muted);
  line-height: 1.45;
}

.update-icon-accent {
  color: var(--accent);
  flex-shrink: 0;
  margin-top: 2px;
}

.update-icon-ok {
  color: var(--success);
  flex-shrink: 0;
  margin-top: 2px;
}

.update-icon-muted {
  color: var(--muted);
  flex-shrink: 0;
  margin-top: 2px;
}

.update-hint-error {
  margin: 0;
  font-size: 12px;
  color: var(--muted);
}

.update-section-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
  margin-bottom: 6px;
}

.update-notes-text {
  margin: 0;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--paper);
  font-family: inherit;
  font-size: 12px;
  line-height: 1.55;
  color: var(--ink);
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 160px;
  overflow-y: auto;
}

.update-cmd-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.update-cmd-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--paper);
}

.update-cmd-row code {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  overflow-x: auto;
  white-space: nowrap;
  color: var(--ink);
}

.update-copy-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  flex-shrink: 0;
}

.update-copy-btn:hover {
  color: var(--accent);
  background: var(--accent-light);
}

.update-dialog-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 12px 16px;
  border-top: 1px solid var(--line);
}

.update-foot-right {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.update-action-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 11px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--muted);
  font-size: 12.5px;
  cursor: pointer;
}

.update-action-btn:hover:not(:disabled) {
  color: var(--ink);
  border-color: var(--accent);
}

.update-primary-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border-radius: 8px;
  background: var(--accent);
  color: var(--on-accent);
  font-size: 12.5px;
  font-weight: 600;
  text-decoration: none;
}

.update-primary-link:hover {
  background: var(--accent-hover);
}
</style>
