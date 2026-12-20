<script setup lang="ts">
// A-18 IP 访问日志：查看每次 HTTP 请求的来源 IP、路径、状态与登录用户（保留 30 天）
import { computed, onBeforeUnmount, watch } from 'vue'
import { listAccessLogs } from '../../api/adminContent'
import type { AccessLogEntry } from '../../api/adminContent'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

type AccessLogFilters = {
  ip?: string
  method?: string
  status_class?: string
  path?: string
  user?: string
}

const METHOD_OPTIONS = [
  { value: 'GET', label: 'GET' },
  { value: 'POST', label: 'POST' },
]

const STATUS_OPTIONS = [
  { value: '2xx', label: '2xx 成功' },
  { value: '3xx', label: '3xx 重定向' },
  { value: '4xx', label: '4xx 客户端错误' },
  { value: '5xx', label: '5xx 服务端错误' },
]

const COLUMNS: TableColumn[] = [
  { key: 'time', label: '时间' },
  { key: 'ip', label: 'IP' },
  { key: 'request', label: '请求' },
  { key: 'status', label: '状态' },
  { key: 'latency', label: '耗时' },
  { key: 'user', label: '用户' },
  { key: 'request_id', label: '请求 ID' },
]

// 筛选条件同步到地址栏（?ip=&method=&status_class=&path=&user=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({
  ip: '',
  method: '',
  status_class: '',
  path: '',
  user: '',
})

const {
  items,
  loading,
  loadingMore,
  hasMore,
  error: listError,
  loaded,
  reload,
  loadMore,
} = useCursorList<AccessLogEntry, AccessLogFilters>({
  fetch: (params) => listAccessLogs(params),
  params: () => ({
    ip: filters.ip.trim() || undefined,
    method: filters.method || undefined,
    status_class: filters.status_class || undefined,
    path: filters.path.trim() || undefined,
    user: filters.user.trim() || undefined,
  }),
})

const initialLoading = computed(() => !loaded.value && !listError.value)

// 输入即筛：180ms 防抖；v-model 在输入法组合期间不会更新，无需额外处理
let filterTimer: ReturnType<typeof setTimeout> | null = null
watch(filters, () => {
  if (filterTimer !== null) clearTimeout(filterTimer)
  filterTimer = setTimeout(() => {
    filterTimer = null
    apply()
    items.value = []
    void reload()
  }, 180)
})

onBeforeUnmount(() => {
  if (filterTimer !== null) clearTimeout(filterTimer)
})

function statusTone(status: number): string {
  if (status >= 500) return 'text-red'
  if (status >= 400) return 'text-warning'
  if (status >= 300) return 'text-ink-2'
  return 'text-green'
}

function userLabel(item: AccessLogEntry): string {
  if (!item.user) return '游客'
  return item.user.nickname || item.user.username || `用户 ${item.user.id}`
}

function usernameLabel(item: AccessLogEntry): string {
  if (!item.user) return ''
  return item.user.username ? `@${item.user.username}` : `#${item.user.id}`
}
</script>

<template>
  <div :class="ui.stack">
    <section :class="[ui.card, ui.cardPad]">
      <h2 :class="ui.pageTitle">IP 访问日志</h2>
      <p :class="ui.pageDesc">
        记录每次 HTTP 请求的来源 IP、方法、路径、状态码、耗时与登录用户；保留 30 天，过期记录由后台定时任务每小时自动清理（逻辑删除，管理端不再显示）。
      </p>
    </section>

    <DataTable
      :columns="COLUMNS"
      :items="items"
      :loading="loading || initialLoading"
      :loading-more="loadingMore"
      :error="listError"
      :has-more="hasMore"
      @load-more="loadMore"
      @retry="reload"
    >
      <template #filters>
        <input
          v-model="filters.ip"
          :class="[ui.input, ui.filterInput, 'min-w-[150px] flex-[1_1_170px]']"
          type="search"
          name="ip"
          placeholder="按 IP 精确筛选"
          aria-label="按 IP 精确筛选"
        />
        <select v-model="filters.method" :class="[ui.input, ui.filterSelect]" aria-label="请求方法筛选">
          <option value="">全部方法</option>
          <option v-for="option in METHOD_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <select v-model="filters.status_class" :class="[ui.input, ui.filterSelect]" aria-label="状态码筛选">
          <option value="">全部状态</option>
          <option v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <div class="relative min-w-[160px] flex-[1_1_220px]">
          <AppIcon
            name="search"
            :size="16"
            class="pointer-events-none absolute top-1/2 left-[11px] -translate-y-1/2 text-ink-3"
          />
          <input
            v-model="filters.path"
            :class="[ui.input, ui.filterInput, 'pl-9!']"
            type="search"
            name="path"
            placeholder="按路径关键词筛选"
            aria-label="按路径关键词筛选"
          />
        </div>
        <input
          v-model="filters.user"
          :class="[ui.input, ui.filterInput, 'min-w-[140px] flex-[1_1_160px]']"
          type="search"
          name="user"
          placeholder="按用户名筛选"
          aria-label="按用户名筛选"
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
        <span
          v-if="column.key === 'time'"
          :class="[ui.mono, 'whitespace-nowrap text-[12.5px] text-ink-2']"
        >
          {{ formatDateTime(item.created_at) }}
        </span>
        <span v-else-if="column.key === 'ip'" :class="[ui.mono, 'whitespace-nowrap font-semibold']">
          {{ item.ip }}
        </span>
        <span v-else-if="column.key === 'request'" :class="[ui.mono, 'block max-w-[360px] [word-break:break-all]']">
          <span class="font-bold text-ink">{{ item.method }}</span>
          <span class="text-ink-2"> {{ item.path }}</span>
        </span>
        <span v-else-if="column.key === 'status'" :class="[ui.mono, 'font-bold', statusTone(item.status)]">
          {{ item.status }}
        </span>
        <span v-else-if="column.key === 'latency'" :class="[ui.mono, 'whitespace-nowrap text-ink-2']">
          {{ item.latency_ms }} ms
        </span>
        <span v-else-if="column.key === 'user'" class="whitespace-nowrap">
          <span class="font-bold">{{ userLabel(item) }}</span>
          <span v-if="item.user" :class="[ui.mono, 'mt-[2px] block text-[11.5px] text-ink-3']">
            {{ usernameLabel(item) }}
          </span>
        </span>
        <span
          v-else-if="column.key === 'request_id'"
          :class="[ui.mono, 'block max-w-[150px] truncate text-[12px] text-ink-3']"
          :title="item.request_id"
        >
          {{ item.request_id || '—' }}
        </span>
      </template>

      <template #empty>没有匹配的访问日志；调整 IP、方法、状态、路径或用户名筛选条件后重试。</template>
    </DataTable>
  </div>
</template>
