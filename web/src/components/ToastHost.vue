<script setup lang="ts">
// 全局 Toast 容器（docs/DESIGN_SYSTEM.md §9.6）：桌面右下、手机顶部；悬停暂停自动消失
import AppIcon from './AppIcon.vue'
import type { IconName } from './icons'
import { useToast } from '../composables/useToast'
import type { ToastKind } from '../composables/useToast'
import { ui } from '../styles/ui'

const { items, dismiss, pause, resume, runAction } = useToast()

const icons: Record<ToastKind, IconName> = {
  success: 'check-circle',
  error: 'alert',
  warning: 'alert',
  info: 'info',
}
</script>

<template>
  <div :class="ui.toastHost" role="status" aria-live="polite">
    <TransitionGroup name="tl-toast">
      <div
        v-for="item in items"
        :key="item.id"
        :class="ui.toast"
        @mouseenter="pause(item.id)"
        @mouseleave="resume(item.id)"
      >
        <AppIcon
          :name="icons[item.kind]"
          :size="18"
          :class="[ui.toastIcon, ui.toastIconVariants[item.kind]]"
        />
        <div :class="ui.toastText">
          <p :class="ui.toastTitle">{{ item.title }}</p>
          <p v-if="item.description" :class="ui.toastDesc">{{ item.description }}</p>
        </div>
        <button v-if="item.action" type="button" :class="ui.toastAction" @click="runAction(item.id)">
          {{ item.action.label }}
        </button>
        <button type="button" :class="ui.toastClose" aria-label="关闭提示" @click="dismiss(item.id)">
          <AppIcon name="x" :size="15" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
