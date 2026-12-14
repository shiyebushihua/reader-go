<script setup lang="ts">
import { ref, watch } from 'vue'
import { AlertTriangle, Info } from 'lucide-vue-next'
import { confirmState, handleConfirm } from '../confirm'

const dialog = ref<HTMLDialogElement>()
watch(() => confirmState.value.visible, visible => {
  if (visible) dialog.value?.showModal()
  else dialog.value?.close()
}, { flush: 'post' })

function cycle(event: KeyboardEvent) {
  const actions = dialog.value?.querySelectorAll('button')
  if (!actions?.length) return
  event.preventDefault()
  actions[document.activeElement === actions[0] ? 1 : 0].focus()
}
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      @cancel.prevent="handleConfirm(false)"
      @keydown.tab="cycle"
      @keydown.stop
      aria-describedby="confirm-message"
      class="confirm-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="confirm-modal-title"
      @click.self="handleConfirm(false)"
    >
      <div class="confirm-card" :class="{ 'is-danger': confirmState.danger }">
        <div class="confirm-header">
          <div class="confirm-icon" :class="confirmState.danger ? 'icon-danger' : 'icon-info'">
            <AlertTriangle v-if="confirmState.danger" :size="22" />
            <Info v-else :size="22" />
          </div>
          <div class="confirm-heading">
            <h3 id="confirm-modal-title" class="confirm-title">{{ confirmState.title }}</h3>
            <p id="confirm-message" class="confirm-message">{{ confirmState.message }}</p>
          </div>
        </div>

        <div class="confirm-actions">
          <button
            autofocus
            type="button"
            class="button confirm-btn-cancel"
            @click="handleConfirm(false)"
          >
            {{ confirmState.cancelText }}
          </button>
          <button
            type="button"
            class="button"
            :class="confirmState.danger ? 'danger-button' : 'primary'"
            @click="handleConfirm(true)"
          >
            {{ confirmState.confirmText }}
          </button>
        </div>
      </div>
    </dialog>
  </Teleport>
</template>
