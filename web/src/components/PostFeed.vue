<script setup lang="ts">
// 信息流容器（docs/DESIGN_SYSTEM.md §5.1、§9.8）：
// 单列容器 + 吸顶列头；加载用骨架屏，错误优先于空态，滚动到底自动加载下一页。
import { onBeforeUnmount, ref, watch } from 'vue'
import EmptyState from './EmptyState.vue'
import SkeletonPost from './SkeletonPost.vue'
import type { IconName } from './icons'
import { ui } from '../styles/ui'

withDefaults(
  defineProps<{
    /** 列标题；留空时由 head 插槽自行提供 */
    title?: string
    loading: boolean
    loadingMore: boolean
    /** 错误文案，空串表示没有错误 */
    error: string
    loaded: boolean
    hasMore: boolean
    count: number
    emptyIcon?: IconName
    emptyTitle: string
    emptyDescription?: string
    /** 首屏骨架条数 */
    skeletonCount?: number
  }>(),
  { title: '', emptyIcon: 'info', emptyDescription: '', skeletonCount: 4 },
)

const emit = defineEmits<{
  (event: 'load-more'): void
  (event: 'retry'): void
}>()

// 哨兵：滚动到距底部约 200px 时自动加载；按钮保留为键盘与降级入口
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | null = null

if (typeof IntersectionObserver !== 'undefined') {
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) emit('load-more')
    },
    { rootMargin: '200px' },
  )
}

watch(sentinel, (element, previous) => {
  if (previous) observer?.unobserve(previous)
  if (element) observer?.observe(element)
})

onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <section :class="ui.feed">
    <div v-if="title || $slots.head" :class="ui.feedHead">
      <h1 v-if="title" :class="ui.feedTitle">{{ title }}</h1>
      <slot name="head" />
    </div>
    <slot name="top" />

    <template v-if="loading">
      <SkeletonPost v-for="index in skeletonCount" :key="index" />
    </template>

    <div
      v-else-if="error && count === 0"
      class="grid justify-items-center gap-2 px-6 py-14 text-center"
    >
      <p class="m-0 text-[15px] font-bold text-ink">内容加载失败</p>
      <p class="m-0 max-w-[38ch] text-[13.5px] text-ink-3">{{ error }}</p>
      <button
        :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'mt-3']"
        type="button"
        @click="emit('retry')"
      >
        重试
      </button>
    </div>

    <EmptyState
      v-else-if="loaded && count === 0"
      :icon="emptyIcon"
      :title="emptyTitle"
      :description="emptyDescription"
    >
      <slot name="empty-action" />
    </EmptyState>

    <template v-else>
      <slot />
      <template v-if="loadingMore">
        <SkeletonPost v-for="index in 2" :key="'more-' + index" />
      </template>
      <div v-else-if="hasMore" ref="sentinel" :class="ui.feedMore">
        <button
          :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
          type="button"
          @click="emit('load-more')"
        >
          加载更多
        </button>
      </div>
      <p v-else-if="count > 0" :class="ui.feedEnd">已经到底了</p>
      <p v-if="error" :class="[ui.alert, ui.alertVariants.error.root, 'mx-5 mb-5']">{{ error }}</p>
    </template>
  </section>
</template>
