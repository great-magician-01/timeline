<script setup lang="ts">
// 帖子骨架（docs/DESIGN_SYSTEM.md §9.8）：与 PostCard 节奏一致，用于首屏加载与「加载更多」
import SkeletonBlock from './SkeletonBlock.vue'
import { ui } from '../styles/ui'
</script>

<template>
  <div :class="ui.post" aria-hidden="true">
    <div class="flex items-center gap-3">
      <SkeletonBlock shape="avatar" class="size-10" />
      <div class="grid flex-1 gap-[7px]">
        <SkeletonBlock shape="title" class="w-[32%]" />
        <SkeletonBlock class="w-[22%]" />
      </div>
    </div>
    <SkeletonBlock />
    <SkeletonBlock class="w-[92%]" />
    <SkeletonBlock class="w-[64%]" />
    <div class="flex gap-[18px]">
      <SkeletonBlock shape="pill" class="w-12" />
      <SkeletonBlock shape="pill" class="w-12" />
      <SkeletonBlock shape="pill" class="w-12" />
      <SkeletonBlock shape="pill" class="w-6" />
    </div>
  </div>
</template>
