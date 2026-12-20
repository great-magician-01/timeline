<script setup lang="ts">
// 表单字段包装：统一 label、必填标记、说明与错误展示；通过插槽属性给出无障碍关联所需的 id
// 说明默认收进 label 旁的图标提示（悬停 / 聚焦 / 点按显示）；需要一直可见的动态状态用 inline-hint。
import { computed } from 'vue'
import InfoTip from './InfoTip.vue'
import { ui } from '../styles/ui'

const props = defineProps<{
  label: string
  inputId: string
  hint?: string
  inlineHint?: boolean
  error?: string
  required?: boolean
}>()

/** 控件应通过 aria-describedby 关联的说明或错误文案 */
const describedBy = computed(() =>
  props.error ? `${props.inputId}-error` : props.hint ? `${props.inputId}-hint` : undefined,
)
const invalid = computed(() => Boolean(props.error))
</script>

<template>
  <div :class="ui.field">
    <div :class="ui.fieldLabelRow">
      <label :class="ui.fieldLabelInline" :for="inputId"
        >{{ label }}<span v-if="required" class="text-red" aria-hidden="true"> *</span></label
      >
      <InfoTip v-if="hint && !inlineHint" :id="`${inputId}-hint`" :text="hint" />
    </div>
    <slot :described-by="describedBy" :invalid="invalid" />
    <p v-if="error" :id="`${inputId}-error`" :class="ui.fieldError">{{ error }}</p>
    <p v-else-if="hint && inlineHint" :id="`${inputId}-hint`" :class="ui.fieldHint">{{ hint }}</p>
  </div>
</template>
