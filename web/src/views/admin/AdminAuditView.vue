<script setup lang="ts">
// A-17 审计日志：管理处置、AI 动作、记忆管理与关键权限操作
import { computed, onBeforeUnmount, watch } from 'vue'
import { listAuditLogs } from '../../api/adminContent'
import type { AuditLog } from '../../api/adminContent'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

type AuditFilters = {
  action_type?: string
  admin?: string
}

interface ActionOption {
  value: string
  label: string
}

// 与后端 internal/audit/audit.go 的常量保持一致
const ACTION_OPTIONS: ActionOption[] = [
  { value: 'user_suspend', label: '停用账号' },
  { value: 'user_unsuspend', label: '恢复账号' },
  { value: 'user_approve', label: '通过注册审核' },
  { value: 'user_reject', label: '拒绝注册申请' },
  { value: 'user_reset_password', label: '重置密码' },
  { value: 'user_grant_admin', label: '授权管理员' },
  { value: 'user_revoke_admin', label: '撤销管理员' },
  { value: 'post_delete', label: '删除帖子' },
  { value: 'comment_delete', label: '删除评论' },
  { value: 'attachment_delete', label: '删除附件' },
  { value: 'provider_create', label: '创建模型预设' },
  { value: 'provider_update', label: '修改模型预设' },
  { value: 'provider_delete', label: '删除模型预设' },
  { value: 'ai_create', label: '创建 AI' },
  { value: 'ai_update', label: '更新 AI 资料' },
  { value: 'ai_model_update', label: '更新 AI 模型' },
  { value: 'ai_behavior_update', label: '更新 AI 行为策略' },
  { value: 'ai_enable', label: '启用 AI' },
  { value: 'ai_disable', label: '停用 AI' },
  { value: 'ai_generate', label: 'AI 生成内容' },
  { value: 'ai_publish', label: 'AI 发布内容' },
  { value: 'memory_create', label: '添加记忆' },
  { value: 'memory_update', label: '编辑记忆' },
  { value: 'memory_delete', label: '删除记忆' },
  { value: 'memory_clear', label: '清空记忆' },
  { value: 'task_retry', label: '重试任务' },
  { value: 'task_cancel', label: '取消任务' },
  { value: 'ai_global_start', label: '恢复全局 AI' },
  { value: 'ai_global_stop', label: '全局停止 AI' },
  { value: 'settings_update', label: '更新系统设置' },
  { value: 'settings_registration_update', label: '更新注册开关' },
]

const COLUMNS: TableColumn[] = [
  { key: 'time', label: '时间' },
  { key: 'admin', label: '管理员' },
  { key: 'action', label: '动作类型' },
  { key: 'target', label: '目标' },
  { key: 'detail', label: '详情' },
]

// 筛选条件同步到地址栏（?action_type=&admin=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({ action_type: '', admin: '' })

const {
  items,
  loading,
  loadingMore,
  hasMore,
  error: listError,
  loaded,
  reload,
  loadMore,
} = useCursorList<AuditLog, AuditFilters>({
  fetch: (params) => listAuditLogs(params),
  params: () => ({
    action_type: filters.action_type || undefined,
    admin: filters.admin.trim() || undefined,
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

function actionLabel(value: string): string {
  return ACTION_OPTIONS.find((item) => item.value === value)?.label ?? value
}

function detailJson(detail: Record<string, unknown>): string {
  try {
    return JSON.stringify(detail ?? {}, null, 2)
  } catch {
    return '（详情无法序列化）'
  }
}
</script>

<template>
  <div :class="ui.stack">
    <section :class="[ui.card, ui.cardPad]">
      <h2 :class="ui.pageTitle">审计日志</h2>
      <p :class="ui.pageDesc">管理处置、AI 配置变更与全局开关都会记录在这里，用于追溯操作来源。</p>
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
        <select v-model="filters.action_type" :class="[ui.input, ui.filterSelect]" aria-label="动作类型筛选">
          <option value="">全部动作</option>
          <option v-for="option in ACTION_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}（{{ option.value }}）
          </option>
        </select>
        <div class="relative min-w-[160px] flex-[1_1_240px]">
          <AppIcon
            name="search"
            :size="16"
            class="pointer-events-none absolute top-1/2 left-[11px] -translate-y-1/2 text-ink-3"
          />
          <input
            v-model="filters.admin"
            :class="[ui.input, ui.filterInput, 'pl-9!']"
            type="search"
            name="admin"
            placeholder="按管理员用户名筛选"
            aria-label="按管理员用户名筛选"
          />
        </div>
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
        <span v-else-if="column.key === 'admin'" class="whitespace-nowrap">
          <span class="font-bold">{{ item.admin.nickname || item.admin.username }}</span>
          <span :class="[ui.mono, 'mt-[2px] block text-[11.5px] text-ink-3']">@{{ item.admin.username }}</span>
        </span>
        <span v-else-if="column.key === 'action'" class="whitespace-nowrap">
          {{ actionLabel(item.action_type) }}
          <span :class="[ui.mono, 'mt-[2px] block text-[11.5px] text-ink-3']">{{ item.action_type }}</span>
        </span>
        <span v-else-if="column.key === 'target'" :class="[ui.mono, 'block max-w-[220px] [word-break:break-all]']">
          <template v-if="item.target_type">
            {{ item.target_type }}<template v-if="item.target_id"> · {{ item.target_id }}</template>
          </template>
          <template v-else>—</template>
        </span>
        <pre
          v-else-if="column.key === 'detail'"
          :class="[ui.mono, 'm-0 max-h-[260px] w-full max-w-full overflow-auto rounded-[10px] border border-solid border-border bg-surface-subtle px-3 py-[10px] text-left text-[12px] leading-[1.6] whitespace-pre-wrap [word-break:break-word]']"
        >{{ detailJson(item.detail) }}</pre>
      </template>

      <template #empty>没有匹配的审计记录；调整动作类型或管理员筛选条件后重试。</template>
    </DataTable>
  </div>
</template>
