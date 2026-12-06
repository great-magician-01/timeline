<script setup lang="ts">
// 全局确认对话框（docs/DESIGN_SYSTEM.md §9.7）：Esc 或点击遮罩等同取消；关闭后焦点回到触发元素
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { useConfirm } from '../composables/useConfirm'
import { ui } from '../styles/ui'

const { state, accept, cancel } = useConfirm()
const busy = ref(false)
const confirmButton = ref<HTMLButtonElement | null>(null)

watch(state, (value) => {
  busy.value = false
  if (value) void nextTick(() => confirmButton.value?.focus())
})

async function onConfirm(): Promise<void> {
  const current = state.value
  if (!current || busy.value) return
  if (!current.action) {
    accept()
    return
  }
  busy.value = true
  try {
    await current.action()
    accept()
  } catch {
    // 错误由调用方提示（Toast），对话框保持打开，用户可以重试或取消
  } finally {
    busy.value = false
  }
}

/** 请求执行中不允许取消：避免对话框关闭后服务端操作仍然生效，而调用方按取消处理 */
function requestCancel(): void {
  if (busy.value) return
  cancel()
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && state.value) {
    event.preventDefault()
    requestCancel()
  }
}

onMounted(() => document.addEventListener('keydown', onDocumentKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onDocumentKeydown))
</script>

<template>
  <Teleport to="body">
    <Transition name="tl-scrim">
      <div v-if="state" :class="ui.dialogScrim" @click.self="requestCancel">
        <Transition name="tl-dialog" appear>
          <div :class="ui.dialog" role="alertdialog" aria-modal="true" :aria-label="state.title">
            <div :class="ui.dialogHead">
              <span v-if="state.icon" :class="[ui.dialogIcon, state.danger ? ui.dialogIconDanger : '']">
                <AppIcon :name="state.icon" :size="20" />
              </span>
              <h2 :class="ui.dialogTitle">{{ state.title }}</h2>
            </div>
            <p v-if="state.description" :class="ui.dialogBody">{{ state.description }}</p>
            <div :class="ui.dialogFoot">
              <button
                type="button"
                :class="[ui.button, ui.buttonGhost]"
                :disabled="busy"
                @click="requestCancel"
              >
                {{ state.cancelText ?? '取消' }}
              </button>
              <button
                ref="confirmButton"
                type="button"
                :class="[ui.button, state.danger ? ui.buttonDangerSolid : ui.buttonPrimary]"
                :disabled="busy"
                @click="onConfirm"
              >
                <span v-if="busy" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
                {{ state.confirmText ?? '确认' }}
              </button>
            </div>
          </div>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>
