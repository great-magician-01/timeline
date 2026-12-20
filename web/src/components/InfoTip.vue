<script setup lang="ts">
// 信息提示：标题或字段标签旁的说明图标；悬停、键盘聚焦或点按显示，Esc 与点击外部关闭。
// 提示文本始终保留在 DOM 中（关闭时 sr-only），供 aria-describedby 关联。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { ui } from '../styles/ui'

const props = withDefaults(defineProps<{ text: string; label?: string; id?: string }>(), {
  label: '说明',
})

const generatedId = `tip-${useId()}`
const tipId = computed(() => props.id || generatedId)
const open = ref(false)
const pinned = ref(false)
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const tip = ref<HTMLElement | null>(null)
const pos = ref({ top: -9999, left: -9999 })
/** Esc 关闭后把焦点还给触发器时，避免 focus 事件又把提示重新打开 */
let suppressShow = false
let openListenersBound = false

function show(): void {
  if (suppressShow) return
  open.value = true
}

function hide(): void {
  if (!pinned.value) open.value = false
}

function close(): void {
  pinned.value = false
  open.value = false
}

function toggle(): void {
  if (pinned.value) {
    close()
  } else {
    pinned.value = true
    open.value = true
  }
}

/** 贴近触发器定位；视口边缘自动收拢，下方放不下时翻到上方 */
function place(): void {
  const anchor = trigger.value
  const panel = tip.value
  if (!anchor || !panel) return
  const rect = anchor.getBoundingClientRect()
  const gap = 8
  const width = panel.offsetWidth
  const height = panel.offsetHeight
  const vw = document.documentElement.clientWidth
  const vh = document.documentElement.clientHeight
  let left = rect.left + rect.width / 2 - width / 2
  left = Math.max(gap, Math.min(left, vw - width - gap))
  let top = rect.bottom + gap
  if (top + height > vh - gap) top = rect.top - gap - height
  if (top < gap) top = Math.max(gap, vh - height - gap)
  pos.value = { top, left }
}

function isInside(event: Event): boolean {
  const target = event.target
  if (!(target instanceof Node)) return false
  return Boolean(root.value?.contains(target) || tip.value?.contains(target))
}

function onPointerDown(event: PointerEvent): void {
  if (!open.value || isInside(event)) return
  close()
}

function onBlur(): void {
  close()
}

/** 捕获阶段先于所在弹窗的 Esc 处理：提示打开时只关闭提示，不连带关闭弹窗 */
function onKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || !open.value) return
  event.preventDefault()
  event.stopImmediatePropagation()
  close()
  if (document.activeElement === trigger.value) return
  suppressShow = true
  trigger.value?.focus()
  suppressShow = false
}

function onViewportChange(): void {
  if (open.value) place()
}

function bindOpenListeners(): void {
  if (openListenersBound) return
  openListenersBound = true
  document.addEventListener('pointerdown', onPointerDown)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
}

function unbindOpenListeners(): void {
  if (!openListenersBound) return
  openListenersBound = false
  document.removeEventListener('pointerdown', onPointerDown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
}

watch(open, async (value) => {
  if (!value) {
    unbindOpenListeners()
    return
  }
  bindOpenListeners()
  await nextTick()
  place()
})

// 在挂载时注册（早于父级弹窗的 onMounted），保证 Esc 先经过提示组件
onMounted(() => window.addEventListener('keydown', onKeydown, true))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown, true)
  unbindOpenListeners()
})
</script>

<template>
  <span ref="root" class="inline-flex align-middle">
    <button
      ref="trigger"
      type="button"
      :class="ui.infoTipTrigger"
      :aria-label="props.label"
      :aria-describedby="tipId"
      @mouseenter="show"
      @mouseleave="hide"
      @focus="show"
      @blur="onBlur"
      @click="toggle"
    >
      <AppIcon name="info" :size="15" />
    </button>
  </span>
  <Teleport to="body">
    <div
      v-if="open"
      :id="tipId"
      ref="tip"
      role="tooltip"
      :class="ui.infoTipBody"
      :style="{ top: `${pos.top}px`, left: `${pos.left}px` }"
    >
      {{ props.text }}
    </div>
    <span v-else :id="tipId" class="sr-only">{{ props.text }}</span>
  </Teleport>
</template>
