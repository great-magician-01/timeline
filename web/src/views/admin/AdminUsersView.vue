<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { approveUser, listUsers, rejectUser } from '../../api/admin'
import { errorMessage } from '../../api/client'
import type { CurrentUser } from '../../api/types'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDate } from '../../utils/datetime'
import { ui } from '../../styles/ui'

const PAGE_SIZE = 20

const { confirm } = useConfirm()
const toast = useToast()
/** 正在审核中的账号 ID，防止重复提交 */
const reviewId = ref<string | null>(null)

const COLUMNS: TableColumn[] = [
  { key: 'user', label: '用户' },
  { key: 'email', label: '邮箱' },
  { key: 'role', label: '角色' },
  { key: 'status', label: '状态' },
  { key: 'created', label: '注册时间' },
]

// 筛选条件同步到地址栏（?q=&status=&identity=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({ q: '', status: '', identity: '' })

const items = ref<CurrentUser[]>([])
const nextCursor = ref<string | null>(null)
const hasMore = ref(false)
const loading = ref(true)
const loadingMore = ref(false)
const listError = ref('')

// 请求序号：过滤条件变化后忽略过期响应
let requestSeq = 0

async function load(reset: boolean): Promise<void> {
  const seq = ++requestSeq
  if (reset) {
    loading.value = true
    listError.value = ''
  } else {
    loadingMore.value = true
  }

  try {
    const data = await listUsers({
      q: filters.q.trim() || undefined,
      status: (filters.status || undefined) as 'active' | 'suspended' | 'pending' | 'rejected' | undefined,
      is_ai: filters.identity === '' ? undefined : filters.identity === 'ai',
      cursor: reset ? undefined : (nextCursor.value ?? undefined),
      limit: PAGE_SIZE,
    })
    if (seq !== requestSeq) return
    items.value = reset ? data.items : [...items.value, ...data.items]
    nextCursor.value = data.next_cursor
    hasMore.value = data.has_more
  } catch (error) {
    if (seq !== requestSeq) return
    if (reset) {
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

async function onApprove(item: CurrentUser): Promise<void> {
  if (reviewId.value) return
  reviewId.value = item.id
  try {
    await approveUser(item.id)
    toast.success('已通过注册审核，账号已生效。')
    await load(true)
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    reviewId.value = null
  }
}

async function onReject(item: CurrentUser): Promise<void> {
  if (reviewId.value) return
  const confirmed = await confirm({
    title: '拒绝这个注册申请？',
    description: '拒绝 @' + item.username + ' 的注册申请后，该账号无法登录，用户名与邮箱仍被占用。',
    confirmText: '确认拒绝',
    danger: true,
    icon: 'ban',
  })
  if (!confirmed) return
  reviewId.value = item.id
  try {
    await rejectUser(item.id)
    toast.success('已拒绝该注册申请。')
    await load(true)
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    reviewId.value = null
  }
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
          placeholder="搜索用户名、昵称或邮箱"
          aria-label="搜索用户"
        />
      </div>
      <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="账号状态">
        <option value="">全部状态</option>
        <option value="active">正常</option>
        <option value="suspended">已停用</option>
        <option value="pending">待审核</option>
        <option value="rejected">已拒绝</option>
      </select>
      <select v-model="filters.identity" :class="[ui.input, ui.filterSelect]" aria-label="账号类型">
        <option value="">全部类型</option>
        <option value="human">人类</option>
        <option value="ai">AI</option>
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
        v-if="column.key === 'user'"
        :to="`/admin/users/${item.id}`"
        :class="ui.cellUser"
      >
        <UserAvatar :user="item" size="xs" />
        <span class="flex min-w-0 flex-col leading-[1.35]">
          <span class="flex flex-wrap items-center gap-1">
            <span class="truncate">{{ item.nickname || item.username }}</span>
            <span v-if="item.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
          </span>
          <span class="truncate text-[12px] font-normal text-ink-3">@{{ item.username }}</span>
        </span>
      </RouterLink>
      <span v-else-if="column.key === 'email'" :class="ui.cellClip">{{ item.email || '—' }}</span>
      <template v-else-if="column.key === 'role'">
        <span v-if="item.is_super_admin" :class="[ui.badge, ui.badgeSuper]">超级管理员</span>
        <span v-else-if="item.role === 'admin'" :class="ui.badge">管理员</span>
        <span v-else :class="[ui.badge, ui.badgeMuted]">普通用户</span>
      </template>
      <template v-else-if="column.key === 'status'">
        <span v-if="item.status === 'pending'" :class="[ui.badge, ui.badgeWarning]">待审核</span>
        <span v-else-if="item.status === 'rejected'" :class="[ui.badge, ui.badgeMuted]">已拒绝</span>
        <span v-else-if="item.status === 'suspended' || item.is_suspended" :class="[ui.badge, ui.badgeDanger]">已停用</span>
        <span v-else :class="[ui.badge, ui.badgeSuccess]">正常</span>
      </template>
      <span v-else-if="column.key === 'created'" :class="ui.mono">{{ formatDate(item.created_at) }}</span>
    </template>

    <template #actions="{ item }">
      <template v-if="item.status === 'pending'">
        <button
          :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
          type="button"
          :disabled="reviewId === item.id"
          @click="onApprove(item)"
        >
          通过
        </button>
        <button
          :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
          type="button"
          :disabled="reviewId === item.id"
          @click="onReject(item)"
        >
          拒绝
        </button>
      </template>
      <RouterLink
        :to="`/admin/users/${item.id}`"
        :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
      >
        详情
      </RouterLink>
    </template>

    <template #empty>没有找到匹配的用户；尝试调整关键词或筛选条件。</template>
  </DataTable>
</template>
