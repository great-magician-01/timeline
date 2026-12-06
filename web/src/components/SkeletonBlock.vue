<script setup lang="ts">
// 骨架屏基元（docs/DESIGN_SYSTEM.md §9.8）：--soft 底 + --sk-shine 高光；宽高由使用方给静态类名
import { ui } from '../styles/ui'

withDefaults(defineProps<{ shape?: 'line' | 'title' | 'avatar' | 'block' | 'pill' }>(), {
  shape: 'line',
})
</script>

<template>
  <span :class="[ui.skeleton, ui.skeletonShapes[shape]]" aria-hidden="true"></span>
</template>
