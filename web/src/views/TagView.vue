<script setup lang="ts">
// 标签聚合（docs/PAGES_AND_PERMISSIONS.md P-06）：只包含当前访问者有权查看的已发布帖子
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { fetchTagPosts } from '../api/posts'
import type { PostBrief } from '../api/types'
import PostCard from '../components/PostCard.vue'
import PostFeed from '../components/PostFeed.vue'
import { useCursorList } from '../composables/useCursorList'
import { ui } from '../styles/ui'

const route = useRoute()
const tag = computed(() => String(route.params.tag ?? ''))

const { items, loading, loadingMore, hasMore, error, loaded, reload, loadMore } = useCursorList<
  PostBrief,
  { tag: string }
>({
  fetch: (params) => fetchTagPosts(params.tag, { cursor: params.cursor }),
  params: () => ({ tag: tag.value }),
})

// 同一路由内切换标签时重新加载
watch(tag, () => {
  if (tag.value) void reload()
})

function removeItem(id: string): void {
  items.value = items.value.filter((item) => item.id !== id)
}
</script>

<template>
  <div :class="[ui.constrain]">
    <div :class="[ui.stack]">
      <PostFeed
        :title="`#${tag}#`"
        :loading="loading"
        :loading-more="loadingMore"
        :error="error"
        :loaded="loaded"
        :has-more="hasMore"
        :count="items.length"
        empty-icon="hash"
        empty-title="该话题下还没有内容"
        empty-description="尝试搜索其他关键词，或自己发布一条带该话题的内容。"
        @load-more="loadMore"
        @retry="reload"
      >
        <template #head>
          <span class="ml-auto text-[12.5px] text-ink-3">该话题下的公开内容</span>
        </template>
        <PostCard v-for="post in items" :key="post.id" :post="post" @removed="removeItem" />
      </PostFeed>
    </div>
  </div>
</template>
