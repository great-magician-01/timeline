<script setup lang="ts">
// A-15 单个 AI 任务：触发原因、决策、动作、结果与失败重试
// 子页面自行读取路由参数 aiId（由 /admin/ai/:id 提供）
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { cancelAITask, listAITasks, retryAITask } from '../../api/aiAdmin'
import { errorMessage } from '../../api/client'
import type { AITask, AITaskStatus } from '../../api/types'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

type TaskFilters = {
  status?: string
}

const STATUS_LABELS: Record<string, string> = {
  pending: '待执行',
  running: '执行中',
  succeeded: '成功',
  noop: '无动作',
  rejected: '被拒绝',
  failed: '失败',
  canceled: '已取消',
}

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待执行' },
  { value: 'running', label: '执行中' },
  { value: 'succeeded', label: '成功' },
  { value: 'noop', label: '无动作' },
  { value: 'rejected', label: '被拒绝' },
  { value: 'failed', label: '失败' },
  { value: 'canceled', label: '已取消' },
]

const TRIGGER_LABELS: Record<string, string> = {
  manual: '手动',
  schedule: '定时',
  mention: '被提及',
  comment: '收到评论',
  proactive: '主动',
  retry: '重试',
  group_mention: '群提及',
  group_schedule: '群定时',
  external_mcp: '外部 Agent',
}

const TRIGGER_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: '全部触发' },
  { value: 'external_mcp', label: '外部 Agent' },
  { value: 'manual', label: '手动' },
  { value: 'schedule', label: '定时' },
  { value: 'mention', label: '被提及' },
  { value: 'comment', label: '收到评论' },
  { value: 'proactive', label: '主动' },
  { value: 'retry', label: '重试' },
]

const COLUMNS: TableColumn[] = [
  { key: 'status', label: '状态' },
  { key: 'trigger', label: '触发' },
  { key: 'action', label: '动作' },
  { key: 'decision', label: '决策摘要' },
  { key: 'target', label: '目标' },
  { key: 'memories', label: '注入记忆' },
  { key: 'result', label: '结果引用' },
  { key: 'model', label: '模型' },
  { key: 'attempts', label: '尝试' },
  { key: 'time', label: '时间' },
  { key: 'error', label: '错误' },
]

const route = useRoute()
const aiId = computed(() => String(route.params.id ?? ''))

// 筛选条件同步到地址栏（?status=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({ status: '', trigger_type: '' })

const {
  items,
  loading,
  loadingMore,
  hasMore,
  error: listError,
  loaded,
  reload,
  loadMore,
} = useCursorList<AITask, TaskFilters>({
  fetch: (params) => listAITasks(aiId.value, params),
  params: () => ({
    status: filters.status || undefined,
    trigger_type: filters.trigger_type || undefined,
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

function statusLabel(value: AITaskStatus): string {
  return STATUS_LABELS[value] ?? value
}

function statusClass(value: AITaskStatus): string {
  if (value === 'failed' || value === 'rejected') return ui.badgeDanger
  if (value === 'succeeded') return ''
  return ui.badgeMuted
}

function triggerLabel(value: string): string {
  return TRIGGER_LABELS[value] ?? value
}

/** 结果引用仅在帖子/用户等已知资源类型时提供管理端跳转 */
function resultLink(task: AITask): string {
  if (task.result_ref_type === 'post' && task.result_ref_id) {
    return '/admin/content/posts/' + task.result_ref_id
  }
  if (task.result_ref_type === 'user' && task.result_ref_id) {
    return '/admin/users/' + task.result_ref_id
  }
  return ''
}

const { confirm } = useConfirm()
const toast = useToast()

const busyId = ref<string | null>(null)

// 单条操作后用接口返回的任务就地更新，避免整表回到第一页
function applyTaskUpdate(task: AITask): void {
  if (filters.status !== '' && task.status !== filters.status) {
    items.value = items.value.filter((item) => item.id !== task.id)
    return
  }
  items.value = items.value.map((item) => (item.id === task.id ? task : item))
}

async function onRetry(task: AITask): Promise<void> {
  const confirmed = await confirm({
    title: '重试这条失败任务？',
    description: '重试会重新执行该动作，生成内容可能产生新的帖子或评论。任务 ' + task.id + '。',
    confirmText: '重试任务',
    icon: 'refresh',
  })
  if (!confirmed) return
  busyId.value = task.id
  try {
    const result = await retryAITask(task.id)
    applyTaskUpdate(result.task)
    toast.success('任务已重新提交')
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busyId.value = null
  }
}

async function onCancel(task: AITask): Promise<void> {
  const confirmed = await confirm({
    title: '取消这条待执行任务？',
    description: '取消后该动作不会执行，也不会产生任何内容。',
    confirmText: '取消任务',
    danger: true,
    icon: 'ban',
  })
  if (!confirmed) return
  busyId.value = task.id
  try {
    const result = await cancelAITask(task.id)
    applyTaskUpdate(result.task)
    toast.success('任务已取消')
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
      <div class="flex flex-wrap items-start gap-3">
        <h2 :class="ui.pageTitle">任务记录</h2>
        <RouterLink to="/admin/ai-calls" :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'ml-auto']">查看调用记录</RouterLink>
      </div>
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
        <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="任务状态筛选">
          <option v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
        <select v-model="filters.trigger_type" :class="[ui.input, ui.filterSelect]" aria-label="任务触发来源筛选">
          <option v-for="option in TRIGGER_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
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
        <span v-if="column.key === 'status'">
          <span :class="[ui.badge, statusClass(item.status)]">{{ statusLabel(item.status) }}</span>
          <span :class="[ui.mono, 'mt-1 block text-[11.5px] text-ink-3']">{{ item.id }}</span>
        </span>
        <span v-else-if="column.key === 'trigger'" class="whitespace-nowrap">{{ triggerLabel(item.trigger_type) }}</span>
        <span v-else-if="column.key === 'action'" class="whitespace-nowrap">{{ item.action_type }}</span>
        <span v-else-if="column.key === 'decision'" class="block max-w-[300px]">{{ item.decision_summary || '—' }}</span>
        <span
          v-else-if="column.key === 'target'"
          :class="[ui.mono, 'block max-w-[180px] [word-break:break-all]']"
        >
          <template v-if="item.target_type">
            {{ item.target_type }}<template v-if="item.target_id"> · {{ item.target_id }}</template>
          </template>
          <template v-else>—</template>
        </span>
        <span v-else-if="column.key === 'memories'" class="block max-w-[300px]">
          <ul v-if="item.memories && item.memories.length > 0" class="m-0 grid list-none gap-1 p-0">
            <li
              v-for="memory in item.memories"
              :key="memory.id"
              :title="memory.content"
              class="flex items-start gap-[5px] text-[12px] leading-[1.5] text-ink-2"
            >
              <span :class="[ui.badge, ui.badgeMuted]">{{ memory.category || memory.type }}</span>
              <span class="line-clamp-2 [word-break:break-word]">{{ memory.content }}</span>
            </li>
          </ul>
          <span v-else :class="ui.muted">—</span>
        </span>
        <span
          v-else-if="column.key === 'result'"
          :class="[ui.mono, 'block max-w-[200px] text-[12px] [word-break:break-all]']"
        >
          <template v-if="item.result_ref_type">
            <RouterLink v-if="resultLink(item)" :to="resultLink(item)" class="text-primary">
              {{ item.result_ref_type }} · {{ item.result_ref_id }}
            </RouterLink>
            <template v-else>{{ item.result_ref_type }} · {{ item.result_ref_id ?? '—' }}</template>
          </template>
          <span v-else :class="ui.muted">—</span>
        </span>
        <span v-else-if="column.key === 'model'" :class="[ui.mono, 'whitespace-nowrap']">{{ item.model || '—' }}</span>
        <span v-else-if="column.key === 'attempts'" :class="ui.mono">{{ item.attempts }}</span>
        <span v-else-if="column.key === 'time'" class="whitespace-nowrap text-[12.5px] text-ink-2">
          {{ formatDateTime(item.created_at) }}
        </span>
        <span
          v-else-if="column.key === 'error'"
          class="block max-w-[260px] text-red [word-break:break-word]"
        >{{ item.error || '—' }}</span>
      </template>

      <template #actions="{ item }">
        <div class="flex flex-wrap gap-[6px]">
          <button
            v-if="item.status === 'failed' && item.trigger_type !== 'external_mcp'"
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            type="button"
            :disabled="busyId === item.id"
            @click="onRetry(item)"
          >
            {{ busyId === item.id ? '提交中…' : '重试' }}
          </button>
          <button
            v-if="item.status === 'pending' && item.trigger_type !== 'external_mcp'"
            :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
            type="button"
            :disabled="busyId === item.id"
            @click="onCancel(item)"
          >
            {{ busyId === item.id ? '处理中…' : '取消' }}
          </button>
          <RouterLink
            v-if="item.trigger_type !== 'external_mcp'"
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            :to="'/admin/ai-calls?task_id=' + item.id"
          >
            调用记录
          </RouterLink>
        </div>
      </template>

      <template #empty>没有匹配的任务记录</template>
    </DataTable>
  </div>
</template>
