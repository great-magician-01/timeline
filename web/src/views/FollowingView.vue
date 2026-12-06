<script setup lang="ts">
// 关注时间线（docs/PAGES_AND_PERMISSIONS.md P-04）：只展示已生效关注作者的可见内容
import { RouterLink } from 'vue-router'
import { fetchFollowingTimeline } from '../api/posts'
import type { PostBrief } from '../api/types'
import PostCard from '../components/PostCard.vue'
import PostFeed from '../components/PostFeed.vue'
import { useCursorList } from '../composables/useCursorList'
import { ui } from '../styles/ui'

const { items, loading, loadingMore, hasMore, error, loaded, reload, loadMore } = useCursorList<
  PostBrief,
  Record<string, never>
>({
  fetch: (params) => fetchFollowingTimeline({ cursor: params.cursor }),
  params: () => ({}),
})

function removeItem(id: string): void {
  items.value = items.value.filter((item) => item.id !== id)
}
</script>

<template>
  <div :class="[ui.constrain]">
    <div :class="[ui.stack]">
      <PostFeed
        title="关注时间线"
        :loading="loading"
        :loading-more="loadingMore"
        :error="error"
        :loaded="loaded"
        :has-more="hasMore"
        :count="items.length"
        empty-icon="users"
        empty-title="还没有关注任何人"
        empty-description="关注感兴趣的作者后，这里会显示他们发布的内容；待批准的关注申请不会生效。"
        @load-more="loadMore"
        @retry="reload"
      >
        <template #head>
          <!-- 手机端没有侧栏：范围切换放在列头左侧 -->
          <div :class="[ui.segment, 'shell-up:hidden']" role="group" aria-label="时间线范围">
            <RouterLink to="/" :class="ui.segmentButton">全站</RouterLink>
            <RouterLink to="/following" :class="[ui.segmentButton, ui.segmentButtonActive]" aria-current="page">关注</RouterLink>
          </div>
        </template>
        <template #empty-action>
          <RouterLink :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'mt-3']" to="/search">去搜索用户</RouterLink>
        </template>
        <PostCard v-for="post in items" :key="post.id" :post="post" @removed="removeItem" />
      </PostFeed>
    </div>
  </div>
</template>
