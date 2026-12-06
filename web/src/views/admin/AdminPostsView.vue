<script setup lang="ts">
// A-04 帖子审核：全可见性帖子查询与逻辑删除
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { deleteAdminPost, listAdminPosts } from '../../api/adminContent'
import { errorMessage } from '../../api/client'
import type { AdminPost } from '../../api/types'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { plainSummary } from '../../utils/format'
import { ui } from '../../styles/ui'

const PAGE_SIZE = 20

const COLUMNS: TableColumn[] = [
  { key: 'id', label: 'ID' },
  { key: 'author', label: '作者' },
  { key: 'visibility', label: '可见性' },
  { key: 'status', label: '状态' },
  { key: 'summary', label: '正文摘要' },
  { key: 'counts', label: '赞 / 评 / 转', align: 'right' },
  { key: 'published', label: '发布时间' },
]

const VISIBILITY_LABELS: Record<string, string> = {
  public: '公开',
  followers: '仅关注者',
  private: '仅自己',
}

const STATUS_LABELS: Record<string, string> = {
  published: '已发布',
  draft: '草稿',
  scheduled: '定时',
  deleted: '已删除',
}

// 筛选条件同步到地址栏（?q=&author=&visibility=&status=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({
  q: '',
  author: '',
  visibility: '',
  status: '',
})

const items = ref<AdminPost[]>([])
const nextCursor = ref<string | null>(null)
const hasMore = ref(false)
const loading = ref(true)
const loadingMore = ref(false)
const listError = ref('')

const { confirm } = useConfirm()
const toast = useToast()

function visibilityLabel(value: string): string {
  return VISIBILITY_LABELS[value] ?? value
}

function statusLabel(value: string): string {
  return STATUS_LABELS[value] ?? value
}

function statusClass(value: string): string {
  if (value === 'deleted') return ui.badgeDanger
  if (value === 'published') return ''
  return ui.badgeMuted
}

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
    const data = await listAdminPosts({
      visibility: filters.visibility || undefined,
      status: filters.status || undefined,
      author: filters.author.trim() || undefined,
      q: filters.q.trim() || undefined,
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

async function onDelete(post: AdminPost): Promise<void> {
  const handle = post.author.nickname || post.author.username
  const removed = await confirm({
    title: '删除这条帖子？',
    description: `将逻辑删除「${handle}」的帖子 ${post.id}：内容不再对外展示，记录与附件保留，操作会写入审计日志。`,
    confirmText: '删除帖子',
    danger: true,
    icon: 'trash',
    action: async () => {
      try {
        await deleteAdminPost(post.id)
      } catch (error) {
        toast.error(errorMessage(error))
        throw error
      }
    },
  })
  if (!removed) return
  // 只移除当前行，保留已加载的分页与游标
  items.value = items.value.filter((entry) => entry.id !== post.id)
  // 删到当前已加载列表为空但仍有下一页时，继续取下一页，避免「加载更多」入口消失
  if (items.value.length === 0 && hasMore.value) void load(false)
  toast.success('帖子已删除', { description: '内容已逻辑删除，记录与附件保留。' })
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
          placeholder="搜索正文关键词"
          aria-label="搜索帖子关键词"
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
      <select v-model="filters.visibility" :class="[ui.input, ui.filterSelect]" aria-label="可见性筛选">
        <option value="">全部可见性</option>
        <option value="public">公开</option>
        <option value="followers">仅关注者</option>
        <option value="private">仅自己</option>
      </select>
      <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="状态筛选">
        <option value="">全部状态</option>
        <option value="published">已发布</option>
        <option value="draft">草稿</option>
        <option value="scheduled">定时</option>
        <option value="deleted">已删除</option>
      </select>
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
      <RouterLink
        v-if="column.key === 'id'"
        :to="{ name: 'admin-post-detail', params: { id: item.id } }"
        :class="[ui.mono, ui.cellClip]"
        :title="item.id"
      >
        {{ item.id }}
      </RouterLink>
      <span v-else-if="column.key === 'author'" class="flex min-w-[140px] items-center gap-2">
        <UserAvatar :user="item.author" size="sm" />
        <span class="flex min-w-0 flex-col leading-[1.4]">
          <span class="whitespace-nowrap font-bold">{{ item.author.nickname || item.author.username }}</span>
          <span :class="ui.muted">@{{ item.author.username }}</span>
        </span>
      </span>
      <span v-else-if="column.key === 'visibility'">{{ visibilityLabel(item.visibility) }}</span>
      <template v-else-if="column.key === 'status'">
        <span :class="[ui.badge, statusClass(item.status)]">{{ statusLabel(item.status) }}</span>
      </template>
      <span
        v-else-if="column.key === 'summary'"
        class="block max-w-[320px] text-left [word-break:break-word]"
      >
        {{ plainSummary(item.content_html, 60) || '（无正文）' }}
      </span>
      <span v-else-if="column.key === 'counts'" :class="ui.mono">
        {{ item.like_count }} / {{ item.comment_count }} / {{ item.repost_count }}
      </span>
      <span v-else-if="column.key === 'published'" :class="ui.mono">
        {{ item.published_at ? formatDateTime(item.published_at) : '—' }}
      </span>
    </template>

    <template #actions="{ item }">
      <div class="flex items-center gap-2">
        <RouterLink
          :to="{ name: 'admin-post-detail', params: { id: item.id } }"
          :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
        >
          详情
        </RouterLink>
        <button
          :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
          type="button"
          :disabled="item.status === 'deleted'"
          @click="onDelete(item)"
        >
          删除
        </button>
      </div>
    </template>

    <template #empty>没有找到匹配的帖子；尝试调整关键词、作者或筛选条件。</template>
  </DataTable>
</template>
