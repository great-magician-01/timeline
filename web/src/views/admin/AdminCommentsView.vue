<script setup lang="ts">
// A-05 评论审核：评论查询与逻辑删除
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { deleteAdminComment, listAdminComments } from '../../api/adminContent'
import { errorMessage } from '../../api/client'
import type { AdminComment } from '../../api/types'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

const PAGE_SIZE = 20

const COLUMNS: TableColumn[] = [
  { key: 'author', label: '作者' },
  { key: 'content', label: '评论内容' },
  { key: 'status', label: '状态' },
  { key: 'post', label: '原帖' },
  { key: 'created', label: '发布时间' },
]

// 筛选条件同步到地址栏（?q=&author=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({
  q: '',
  author: '',
})

const items = ref<AdminComment[]>([])
const nextCursor = ref<string | null>(null)
const hasMore = ref(false)
const loading = ref(true)
const loadingMore = ref(false)
const listError = ref('')

const { confirm } = useConfirm()
const toast = useToast()

// 请求序号：过滤条件变化后忽略过期响应
let requestSeq = 0

async function load(resetPage: boolean): Promise<void> {
  if (!resetPage && (loading.value || loadingMore.value || !hasMore.value)) return
  const seq = ++requestSeq
  listError.value = ''
  if (resetPage) {
    loading.value = true
    loadingMore.value = false
  } else {
    loadingMore.value = true
  }

  try {
    const data = await listAdminComments({
      q: filters.q.trim() || undefined,
      author: filters.author.trim() || undefined,
      cursor: resetPage ? undefined : (nextCursor.value ?? undefined),
      limit: PAGE_SIZE,
    })
    if (seq !== requestSeq) return
    items.value = resetPage ? data.items : [...items.value, ...data.items]
    nextCursor.value = data.next_cursor
    hasMore.value = data.has_more
  } catch (error) {
    if (seq !== requestSeq) return
    if (resetPage) {
      items.value = []
      nextCursor.value = null
      hasMore.value = false
    }
    listError.value = errorMessage(error)
  } finally {
    if (seq === requestSeq) {
      loading.value = false
      loadingMore.value = false
    }
  }
}

// 输入即筛：180ms 防抖；v-model 在输入法组合期间不会更新，无需额外处理
let filterTimer: ReturnType<typeof setTimeout> | null = null
watch(filters, () => {
  if (filterTimer !== null) clearTimeout(filterTimer)
  filterTimer = setTimeout(() => {
    filterTimer = null
    apply()
    void load(true)
  }, 180)
})

onBeforeUnmount(() => {
  if (filterTimer !== null) clearTimeout(filterTimer)
})

onMounted(() => void load(true))

async function onDelete(comment: AdminComment): Promise<void> {
  const handle = comment.author.nickname || comment.author.username
  const removed = await confirm({
    title: '删除这条评论？',
    description: `将逻辑删除「${handle}」的评论 ${comment.id}：评论不再展示，记录保留，操作会写入审计日志。`,
    confirmText: '删除评论',
    danger: true,
    icon: 'trash',
    action: async () => {
      try {
        await deleteAdminComment(comment.id)
      } catch (error) {
        toast.error(errorMessage(error))
        throw error
      }
    },
  })
  if (!removed) return
  // 只移除当前行，保留已加载的分页与游标
  items.value = items.value.filter((entry) => entry.id !== comment.id)
  // 删到当前已加载列表为空但仍有下一页时，继续取下一页，避免「加载更多」入口消失
  if (items.value.length === 0 && hasMore.value) void load(false)
  toast.success('评论已删除', { description: '评论已逻辑删除，记录保留。' })
}
</script>

<template>
  <DataTable
    :columns="COLUMNS"
    :items="items"
    :loading="loading"
    :loading-more="loadingMore"
    :error="listError"
    :has-more="hasMore"
    @load-more="load(false)"
    @retry="load(true)"
  >
    <template #filters>
      <div class="relative min-w-[160px] flex-[1_1_240px]">
        <AppIcon
          name="search"
          :size="16"
          class="pointer-events-none absolute top-1/2 left-[11px] -translate-y-1/2 text-ink-3"
        />
        <input
          v-model="filters.q"
          :class="[ui.input, ui.filterInput, 'pl-9!']"
          type="search"
          name="q"
          placeholder="搜索评论关键词"
          aria-label="搜索评论关键词"
        />
      </div>
      <input
        v-model="filters.author"
        :class="[ui.input, ui.filterInput]"
        type="search"
        name="author"
        placeholder="作者用户名"
        aria-label="按作者用户名筛选"
      />
      <button
        v-if="hasActive()"
        :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
        type="button"
        @click="reset"
      >
        重置
      </button>
      <span :class="ui.filterCount">{{ items.length }} 条</span>
    </template>

    <template #cell="{ item, column }">
      <span v-if="column.key === 'author'" class="flex min-w-[140px] items-center gap-2">
        <UserAvatar :user="item.author" size="sm" />
        <span class="flex min-w-0 flex-col leading-[1.4]">
          <span class="flex flex-wrap items-center gap-1">
            <span class="whitespace-nowrap font-bold">{{ item.author.nickname || item.author.username }}</span>
            <span v-if="item.author.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
          </span>
          <span :class="ui.muted">@{{ item.author.username }}</span>
        </span>
      </span>
      <template v-else-if="column.key === 'content'">
        <!-- content_html 由后端清洗 -->
        <div
          v-if="item.content_html"
          class="max-h-[200px] max-w-[420px] overflow-y-auto text-left text-[13.5px] leading-[1.7] [word-break:break-word] [&_img]:h-auto [&_img]:max-w-full"
          v-html="item.content_html"
        ></div>
        <span v-else :class="ui.muted">（无正文）</span>
      </template>
      <template v-else-if="column.key === 'status'">
        <span
          :class="[ui.badge, item.status === 'deleted' ? ui.badgeDanger : ui.badgeSuccess]"
        >
          {{ item.status === 'deleted' ? '已删除' : '正常' }}
        </span>
      </template>
      <RouterLink
        v-else-if="column.key === 'post'"
        :to="{ name: 'admin-post-detail', params: { id: item.post_id } }"
        :class="[ui.mono, ui.cellClip]"
        :title="item.post_id"
      >
        {{ item.post_id }}
      </RouterLink>
      <span v-else-if="column.key === 'created'" :class="ui.mono">
        {{ formatDateTime(item.created_at) }}
      </span>
    </template>

    <template #actions="{ item }">
      <button
        :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
        type="button"
        :disabled="item.status === 'deleted'"
        @click="onDelete(item)"
      >
        删除
      </button>
    </template>

    <template #empty>没有找到匹配的评论；尝试调整关键词或作者筛选条件。</template>
  </DataTable>
</template>
