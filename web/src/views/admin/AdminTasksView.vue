<script setup lang="ts">
// A-16 全局任务：后台作业状态、失败信息与重试/取消
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { cancelTask, listTasks, retryTask } from '../../api/aiAdmin'
import { errorMessage } from '../../api/client'
import type { BackgroundJob } from '../../api/types'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

type TaskFilters = {
  type?: string
  status?: string
}

const JOB_TYPES: { value: string; label: string }[] = [
  { value: 'post_publish', label: '定时发布' },
  { value: 'media_derivative', label: '媒体衍生文件' },
  { value: 'ai_schedule', label: 'AI 调度' },
  { value: 'ai_task', label: 'AI 任务' },
  { value: 'memory_consolidation', label: '记忆整理' },
  { value: 'attachment_cleanup', label: '附件清理' },
  { value: 'ai_call_log_cleanup', label: '调用记录清理' },
]

const STATUS_LABELS: Record<string, string> = {
  pending: '待执行',
  running: '执行中',
  succeeded: '成功',
  failed: '失败',
  paused: '已暂停',
  canceled: '已取消',
}

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待执行' },
  { value: 'running', label: '执行中' },
  { value: 'succeeded', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'paused', label: '已暂停' },
  { value: 'canceled', label: '已取消' },
]

const COLUMNS: TableColumn[] = [
  { key: 'id', label: 'ID' },
  { key: 'type', label: '作业类型' },
  { key: 'ref', label: '引用对象' },
  { key: 'status', label: '状态' },
  { key: 'run', label: '运行时间' },
  { key: 'attempts', label: '尝试次数' },
  { key: 'error', label: '最后错误' },
]

// 筛选条件同步到地址栏（?type=&status=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({ type: '', status: '' })

const {
  items,
  loading,
  loadingMore,
  hasMore,
  error: listError,
  loaded,
  reload,
  loadMore,
} = useCursorList<BackgroundJob, TaskFilters>({
  fetch: (params) => listTasks(params),
  params: () => ({
    type: filters.type || undefined,
    status: filters.status || undefined,
  }),
})

const initialLoading = computed(() => !loaded.value && !listError.value)

// 输入即筛：180ms 防抖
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

function typeLabel(value: string): string {
  return JOB_TYPES.find((item) => item.value === value)?.label ?? value
}

function statusLabel(value: string): string {
  return STATUS_LABELS[value] ?? value
}

function statusClass(value: string): string {
  if (value === 'failed') return ui.badgeDanger
  if (value === 'succeeded') return ''
  return ui.badgeMuted
}

const { confirm } = useConfirm()
const toast = useToast()

const busyId = ref<string | null>(null)

// 单条操作后用接口返回的作业就地更新，避免整表回到第一页
function applyJobUpdate(job: BackgroundJob): void {
  const matches = (filters.status === '' || job.status === filters.status) && (filters.type === '' || job.job_type === filters.type)
  if (!matches) {
    items.value = items.value.filter((item) => item.id !== job.id)
    return
  }
  items.value = items.value.map((item) => (item.id === job.id ? job : item))
}

async function onRetry(job: BackgroundJob): Promise<void> {
  const confirmed = await confirm({
    title: '重试这个后台作业？',
    description: '将重新执行「' + typeLabel(job.job_type) + '」的后台处理，可能再次产生外部副作用（如发布内容）。作业 ' + job.id + '。',
    confirmText: '重试作业',
    icon: 'refresh',
  })
  if (!confirmed) return
  busyId.value = job.id
  try {
    const result = await retryTask(job.id)
    applyJobUpdate(result.job)
    toast.success('作业已重新排队', { description: '可在列表中查看最新状态。' })
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busyId.value = null
  }
}

async function onCancel(job: BackgroundJob): Promise<void> {
  const confirmed = await confirm({
    title: '取消这个后台作业？',
    description: '取消后作业不会再执行，已完成的业务数据保持不变。',
    confirmText: '取消作业',
    danger: true,
    icon: 'ban',
  })
  if (!confirmed) return
  busyId.value = job.id
  try {
    const result = await cancelTask(job.id)
    applyJobUpdate(result.job)
    toast.success('作业已取消')
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busyId.value = null
  }
}
</script>

<template>
  <div :class="ui.stack">
    <section :class="[ui.card, ui.cardPad]">
      <h2 :class="ui.pageTitle">全局任务</h2>
      <p :class="ui.pageDesc">
        定时发布、媒体处理、记忆整理与 AI 动作都由后台作业驱动；失败作业可重试，待执行作业可取消。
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
        <select v-model="filters.type" :class="[ui.input, ui.filterSelect]" aria-label="作业类型筛选">
          <option value="">全部类型</option>
          <option v-for="item in JOB_TYPES" :key="item.value" :value="item.value">{{ item.label }}</option>
        </select>
        <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="作业状态筛选">
          <option v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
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
        <span
          v-if="column.key === 'id'"
          :class="[ui.mono, 'block max-w-[150px] truncate text-[12.5px] text-ink-3']"
          :title="item.id"
        >{{ item.id }}</span>
        <span v-else-if="column.key === 'type'" class="whitespace-nowrap">{{ typeLabel(item.job_type) }}</span>
        <span
          v-else-if="column.key === 'ref'"
          :class="[ui.mono, 'block max-w-[200px] [word-break:break-all]']"
        >
          <template v-if="item.ref_type">
            {{ item.ref_type }}<template v-if="item.ref_id"> · {{ item.ref_id }}</template>
          </template>
          <template v-else>—</template>
        </span>
        <span v-else-if="column.key === 'status'" :class="[ui.badge, statusClass(item.status)]">
          {{ statusLabel(item.status) }}
        </span>
        <span v-else-if="column.key === 'run'" class="whitespace-nowrap text-[12.5px] text-ink-2">
          {{ formatDateTime(item.run_at) }}
          <span class="mt-[2px] block text-[11.5px] text-ink-3">更新于 {{ formatDateTime(item.updated_at) }}</span>
        </span>
        <span v-else-if="column.key === 'attempts'" :class="ui.mono">{{ item.attempts }} / {{ item.max_attempts }}</span>
        <span
          v-else-if="column.key === 'error'"
          class="block max-w-[260px] text-red [word-break:break-word]"
        >{{ item.last_error || '—' }}</span>
      </template>

      <template #actions="{ item }">
        <div class="flex flex-wrap gap-[6px]">
          <button
            v-if="item.status === 'failed'"
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            type="button"
            :disabled="busyId === item.id"
            @click="onRetry(item)"
          >
            {{ busyId === item.id ? '提交中…' : '重试' }}
          </button>
          <button
            v-else-if="item.status === 'pending'"
            :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
            type="button"
            :disabled="busyId === item.id"
            @click="onCancel(item)"
          >
            {{ busyId === item.id ? '处理中…' : '取消' }}
          </button>
          <span v-else :class="ui.muted">—</span>
        </div>
      </template>

      <template #empty>没有匹配的后台作业；调整作业类型或状态筛选条件后重试。</template>
    </DataTable>

    <p :class="[ui.muted, 'm-0']">
      单个 AI 的任务记录请在
      <RouterLink to="/admin/ai">AI 管理</RouterLink>
      中选择具体 AI 查看。
    </p>
  </div>
</template>
