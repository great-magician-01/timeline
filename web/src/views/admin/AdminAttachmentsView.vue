<script setup lang="ts">
// 管理后台附件管理：按上传者、帖子、用途、状态与关键词筛选，支持逻辑删除（写审计）
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { deleteAdminAttachment, listAdminAttachments } from '../../api/adminContent'
import { errorMessage } from '../../api/client'
import type { AdminAttachment } from '../../api/types'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { formatBytes } from '../../utils/format'
import { ui } from '../../styles/ui'

const PAGE_SIZE = 20

const COLUMNS: TableColumn[] = [
  { key: 'id', label: 'ID' },
  { key: 'uploader', label: '上传者' },
  { key: 'post', label: '帖子' },
  { key: 'purposeKind', label: '用途 / 类型' },
  { key: 'filename', label: '文件名' },
  { key: 'size', label: '大小', align: 'right' },
  { key: 'status', label: '状态' },
  { key: 'created', label: '上传时间' },
]

const STATUS_LABELS: Record<string, string> = {
  available: '可用',
  processing: '处理中',
  failed: '处理失败',
  deleted: '已删除',
}

const PURPOSE_LABELS: Record<string, string> = {
  post: '帖子附件',
  avatar: '头像',
}

const KIND_LABELS: Record<string, string> = {
  image: '图片',
  video: '视频',
  file: '文件',
}

// 筛选条件同步到地址栏（?q=&uploader_id=&post_id=&purpose=&status=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({
  q: '',
  uploader_id: '',
  post_id: '',
  purpose: '',
  status: '',
})

const items = ref<AdminAttachment[]>([])
const nextCursor = ref<string | null>(null)
const hasMore = ref(false)
const loading = ref(true)
const loadingMore = ref(false)
const listError = ref('')

const { confirm } = useConfirm()
const toast = useToast()

function statusLabel(value: string): string {
  return STATUS_LABELS[value] ?? value
}

function statusClass(value: string): string {
  if (value === 'deleted' || value === 'failed') return ui.badgeDanger
  if (value === 'processing') return ui.badgeMuted
  return ''
}

function purposeLabel(value: string): string {
  return PURPOSE_LABELS[value] ?? value
}

function kindLabel(value: string): string {
  return KIND_LABELS[value] ?? value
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
    const data = await listAdminAttachments({
      q: filters.q.trim() || undefined,
      uploader_id: filters.uploader_id.trim() || undefined,
      post_id: filters.post_id.trim() || undefined,
      purpose: filters.purpose || undefined,
      status: filters.status || undefined,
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

async function onDelete(attachment: AdminAttachment): Promise<void> {
  const removed = await confirm({
    title: '删除这个附件？',
    description: `将逻辑删除附件「${attachment.original_filename}」：文件与记录保留，只标记失效，操作会写入审计日志。`,
    confirmText: '删除附件',
    danger: true,
    icon: 'trash',
    action: async () => {
      try {
        await deleteAdminAttachment(attachment.id)
      } catch (error) {
        toast.error(errorMessage(error))
        throw error
      }
    },
  })
  if (!removed) return
  // 只移除当前行，保留已加载的分页与游标
  items.value = items.value.filter((entry) => entry.id !== attachment.id)
  // 删到当前已加载列表为空但仍有下一页时，继续取下一页，避免「加载更多」入口消失
  if (items.value.length === 0 && hasMore.value) void load(false)
  toast.success('附件已删除', { description: '文件与记录保留，仅标记失效。' })
}
</script>

<template>
  <div :class="ui.stack">
    <header :class="ui.pageHead">
      <h2 :class="ui.pageTitle">附件管理</h2>
      <p :class="ui.pageDesc">按上传者、帖子、用途与状态筛查附件；删除为逻辑删除并写入审计日志。</p>
    </header>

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
            placeholder="文件名或媒体类型"
            aria-label="搜索附件"
          />
        </div>
        <input
          v-model="filters.uploader_id"
          :class="[ui.input, ui.filterInput]"
          type="search"
          name="uploader_id"
          placeholder="上传者 ID"
          aria-label="按上传者 ID 筛选"
        />
        <input
          v-model="filters.post_id"
          :class="[ui.input, ui.filterInput]"
          type="search"
          name="post_id"
          placeholder="帖子 ID"
          aria-label="按帖子 ID 筛选"
        />
        <select v-model="filters.purpose" :class="[ui.input, ui.filterSelect]" aria-label="按用途筛选">
          <option value="">全部用途</option>
          <option value="post">帖子附件</option>
          <option value="avatar">头像</option>
        </select>
        <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="按状态筛选">
          <option value="">全部状态</option>
          <option value="available">可用</option>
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
        <span :class="ui.filterCount">{{ items.length }} 个</span>
      </template>

      <template #cell="{ item, column }">
        <span v-if="column.key === 'id'" :class="[ui.mono, ui.cellClip]" :title="item.id">
          {{ item.id }}
        </span>
        <template v-else-if="column.key === 'uploader'">
          <span v-if="item.uploader" class="flex min-w-[130px] items-center gap-2">
            <UserAvatar :user="item.uploader" size="sm" />
            <span class="flex min-w-0 flex-col leading-[1.4]">
              <span class="whitespace-nowrap font-bold">{{ item.uploader.nickname || item.uploader.username }}</span>
              <span :class="ui.muted">@{{ item.uploader.username }}</span>
            </span>
          </span>
          <span v-else :class="ui.muted">上传者不可见</span>
        </template>
        <template v-else-if="column.key === 'post'">
          <RouterLink
            v-if="item.post_id"
            :to="{ name: 'admin-post-detail', params: { id: item.post_id } }"
            :class="[ui.mono, ui.cellClip]"
            :title="item.post_id"
          >
            {{ item.post_id }}
          </RouterLink>
          <span v-else :class="ui.muted">—</span>
        </template>
        <span v-else-if="column.key === 'purposeKind'">
          {{ purposeLabel(item.purpose) }} / {{ kindLabel(item.kind) }}
        </span>
        <span
          v-else-if="column.key === 'filename'"
          :class="ui.cellClip"
          :title="item.original_filename"
        >
          {{ item.original_filename }}
        </span>
        <span v-else-if="column.key === 'size'" :class="ui.mono">{{ formatBytes(item.size_bytes) }}</span>
        <template v-else-if="column.key === 'status'">
          <span :class="[ui.badge, statusClass(item.status)]">{{ statusLabel(item.status) }}</span>
        </template>
        <span v-else-if="column.key === 'created'" :class="ui.mono">
          {{ formatDateTime(item.created_at) }}
        </span>
      </template>

      <template #actions="{ item }">
        <button
          v-if="item.status !== 'deleted'"
          :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
          type="button"
          @click="onDelete(item)"
        >
          删除
        </button>
        <span v-else :class="ui.muted">—</span>
      </template>

      <template #empty>没有匹配的附件；尝试调整关键词、上传者、帖子或筛选条件。</template>
    </DataTable>
  </div>
</template>
