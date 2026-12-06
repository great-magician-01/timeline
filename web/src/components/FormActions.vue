<script setup lang="ts">
// 表单吸底操作条（docs/DESIGN_SYSTEM.md §9.9）：脏状态提示 + 重置 + 保存
import { ui } from '../styles/ui'

withDefaults(
  defineProps<{
    dirty: boolean
    saving?: boolean
    disabled?: boolean
    saveText?: string
    /** 没有未保存修改时显示的状态文案 */
    status?: string
  }>(),
  { saving: false, disabled: false, saveText: '保存修改', status: '所有修改已保存' },
)

const emit = defineEmits<{
  (event: 'save'): void
  (event: 'reset'): void
}>()
</script>

<template>
  <div :class="ui.formActions">
    <span :class="[ui.formStatus, dirty && 'text-warning!']">{{ dirty ? '有未保存的修改' : status }}</span>
    <slot name="extra" />
    <button
      :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
      type="button"
      :disabled="saving || disabled || !dirty"
      @click="emit('reset')"
    >
      重置
    </button>
    <button
      :class="[ui.button, ui.buttonPrimary]"
      type="button"
      :disabled="saving || disabled"
      @click="emit('save')"
    >
      <span v-if="saving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
      {{ saving ? '保存中…' : saveText }}
    </button>
  </div>
</template>
