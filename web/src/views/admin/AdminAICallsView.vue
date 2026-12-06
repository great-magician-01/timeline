<script setup lang="ts">
// A-19 AI 调用记录：每次模型调用的明细与请求/响应内容
// 安全约定：接口不返回 API Key，页面也不显示任何密钥或请求头字段。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { getAICall, listAICalls, listAIs, listProviders } from '../../api/aiAdmin'
import { errorMessage } from '../../api/client'
import type { AICallLog, AICallLogDetail, AIProfile, ModelProvider } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { formatDateTime } from '../../utils/datetime'
import { fromDatetimeLocal } from '../../utils/format'
import { ui } from '../../styles/ui'

type CallFilters = {
  ai_id?: string
  task_id?: string
  provider_id?: string
  status?: 'success' | 'error'
  error_type?: string
  from?: string
  to?: string
}

const COLUMNS: TableColumn[] = [
  { key: 'time', label: '时间' },
  { key: 'ai', label: 'AI' },
  { key: 'provider', label: '预设 / 模型' },
  { key: 'status', label: '状态' },
  { key: 'http', label: 'HTTP' },
  { key: 'error_type', label: '错误类型' },
  { key: 'tokens', label: 'Token（入/出/推理）' },
  { key: 'latency', label: '耗时' },
  { key: 'attempt', label: '尝试' },
]

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'error', label: '失败' },
]

// 筛选条件同步到地址栏；任务页「调用记录」通过 ?task_id= 跳转时自动回填
const { filters, apply, reset, hasActive } = useListQuery({
  ai_id: '',
  task_id: '',
  provider_id: '',
  status: '',
  error_type: '',
  from: '',
  to: '',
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
} = useCursorList<AICallLog, CallFilters>({
  fetch: (params) => listAICalls(params),
  params: () => ({
    ai_id: filters.ai_id || undefined,
    task_id: filters.task_id.trim() || undefined,
    provider_id: filters.provider_id || undefined,
    status: (filters.status || undefined) as 'success' | 'error' | undefined,
    error_type: filters.error_type.trim() || undefined,
    from: filters.from ? fromDatetimeLocal(filters.from) || undefined : undefined,
    to: filters.to ? fromDatetimeLocal(filters.to) || undefined : undefined,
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

// ---------- 下拉选项 ----------
const ais = ref<AIProfile[]>([])
const providers = ref<ModelProvider[]>([])
const optionsError = ref('')

async function loadOptions(): Promise<void> {
  optionsError.value = ''
  try {
    const [aiPage, providerPage] = await Promise.all([listAIs({ limit: 50 }), listProviders({ limit: 50 })])
    ais.value = aiPage.items
    providers.value = providerPage.items
  } catch (error) {
    optionsError.value = errorMessage(error)
  }
}

function aiLabel(ai: AIProfile): string {
  return (ai.user.nickname || ai.user.username) + '（@' + ai.user.username + '）'
}

// ---------- 右侧详情抽屉 ----------
const detailId = ref<string | null>(null)
const detail = ref<AICallLogDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref('')
const detailTrigger = ref<HTMLElement | null>(null)
const closeButton = ref<HTMLButtonElement | null>(null)
let detailSeq = 0

async function loadDetail(id: string): Promise<void> {
  const seq = ++detailSeq
  detailLoading.value = true
  detailError.value = ''
  try {
    const data = await getAICall(id)
    if (seq !== detailSeq || detailId.value !== id) return
    detail.value = data.call
  } catch (error) {
    if (seq !== detailSeq || detailId.value !== id) return
    detailError.value = errorMessage(error)
  } finally {
    if (seq === detailSeq) detailLoading.value = false
  }
}

async function openDetail(call: AICallLog, event: MouseEvent): Promise<void> {
  const trigger = event.currentTarget
  detailTrigger.value = trigger instanceof HTMLElement ? trigger : null
  detailId.value = call.id
  detail.value = null
  detailError.value = ''
  detailLoading.value = true
  await nextTick()
  closeButton.value?.focus()
  void loadDetail(call.id)
}

function retryDetail(): void {
  if (detailId.value) void loadDetail(detailId.value)
}

function closeDetail(): void {
  if (detailId.value === null) return
  detailSeq++
  detailId.value = null
  detail.value = null
  detailError.value = ''
  detailLoading.value = false
  const trigger = detailTrigger.value
  detailTrigger.value = null
  // 关闭后焦点回到触发「详情」按钮
  void nextTick(() => trigger?.focus())
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || detailId.value === null) return
  event.preventDefault()
  closeDetail()
}

onMounted(() => {
  void loadOptions()
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocumentKeydown)
})

function paramsJson(value: Record<string, unknown> | undefined): string {
  if (!value || Object.keys(value).length === 0) return '（无参数快照）'
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return '（参数无法序列化）'
  }
}
</script>

<template>
  <div :class="ui.stack">
    <section :class="[ui.card, ui.cardPad]">
      <h2 :class="ui.pageTitle">AI 调用记录</h2>
      <p :class="ui.pageDesc">
        每次模型调用（含重试）都会记录状态、用量与耗时；内容按后端截断规则保存，绝不包含 API Key。
      </p>
    </section>

    <AlertNote v-if="optionsError" kind="error">筛选下拉加载失败：{{ optionsError }}</AlertNote>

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
        <select v-model="filters.ai_id" :class="[ui.input, ui.filterSelect]" aria-label="按 AI 筛选">
          <option value="">全部 AI</option>
          <option v-for="ai in ais" :key="ai.user.id" :value="ai.user.id">{{ aiLabel(ai) }}</option>
        </select>
        <select v-model="filters.provider_id" :class="[ui.input, ui.filterSelect]" aria-label="按预设筛选">
          <option value="">全部预设</option>
          <option v-for="provider in providers" :key="provider.id" :value="provider.id">
            {{ provider.name }}
          </option>
        </select>
        <input
          v-model="filters.task_id"
          :class="[ui.input, ui.filterInput]"
          type="search"
          name="task_id"
          placeholder="按任务 ID 筛选"
          aria-label="按任务 ID 筛选"
        />
        <input
          v-model="filters.error_type"
          :class="[ui.input, ui.filterInput]"
          type="search"
          name="error_type"
          placeholder="按错误类型筛选"
          aria-label="按错误类型筛选"
        />
        <input
          v-model="filters.from"
          :class="[ui.input, 'h-[34px]! w-auto! min-w-[176px] flex-none']"
          type="datetime-local"
          name="from"
          aria-label="开始时间"
          title="开始时间"
        />
        <input
          v-model="filters.to"
          :class="[ui.input, 'h-[34px]! w-auto! min-w-[176px] flex-none']"
          type="datetime-local"
          name="to"
          aria-label="结束时间"
          title="结束时间"
        />
        <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="调用状态筛选">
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
          v-if="column.key === 'time'"
          :class="[ui.mono, 'whitespace-nowrap text-[12.5px] text-ink-2']"
        >{{ formatDateTime(item.started_at) }}</span>
        <span v-else-if="column.key === 'ai'" class="whitespace-nowrap">
          <template v-if="item.ai">@{{ item.ai.username }}</template>
          <span v-else :class="ui.muted">AI 已不存在</span>
        </span>
        <span v-else-if="column.key === 'provider'" class="block min-w-[140px]">
          {{ item.provider_name || '—' }}
          <span :class="[ui.mono, 'mt-[2px] block text-[11.5px] text-ink-3']">{{ item.model || '—' }}</span>
        </span>
        <span v-else-if="column.key === 'status'" :class="[ui.badge, item.status === 'error' ? ui.badgeDanger : '']">
          {{ item.status === 'error' ? '失败' : '成功' }}
        </span>
        <span v-else-if="column.key === 'http'" :class="ui.mono">{{ item.http_status ?? '—' }}</span>
        <span
          v-else-if="column.key === 'error_type'"
          class="block max-w-[180px] [word-break:break-word]"
        >{{ item.error_type || '—' }}</span>
        <span v-else-if="column.key === 'tokens'" :class="[ui.mono, 'whitespace-nowrap']">
          {{ item.usage_input_tokens ?? '—' }} / {{ item.usage_output_tokens ?? '—' }} /
          {{ item.usage_reasoning_tokens ?? '—' }}
        </span>
        <span v-else-if="column.key === 'latency'" :class="[ui.mono, 'whitespace-nowrap']">{{ item.latency_ms }} ms</span>
        <span v-else-if="column.key === 'attempt'" :class="ui.mono">{{ item.attempt }}</span>
      </template>

      <template #actions="{ item }">
        <button
          :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
          type="button"
          @click="openDetail(item, $event)"
        >
          详情
        </button>
      </template>

      <template #empty>没有匹配的调用记录；调整 AI、预设、状态或时间范围后重试。</template>
    </DataTable>

    <Teleport to="body">
      <div v-if="detailId" :class="ui.drawerScrim" @click.self="closeDetail">
        <aside
          :class="ui.drawer"
          role="dialog"
          aria-modal="true"
          aria-labelledby="ai-call-detail-title"
        >
          <div :class="ui.drawerHead">
            <h2 id="ai-call-detail-title" :class="ui.drawerTitle">调用详情</h2>
            <span v-if="detail?.truncated" :class="[ui.badge, ui.badgeMuted]">内容已截断</span>
            <button
              ref="closeButton"
              :class="[ui.button, ui.buttonGhost, ui.buttonSmall, 'ml-auto']"
              type="button"
              aria-label="关闭详情"
              @click="closeDetail"
            >
              <AppIcon name="x" :size="16" />
              关闭
            </button>
          </div>

          <div :class="ui.drawerBody">
            <p v-if="detailLoading" :class="ui.loadingRow">
              <span :class="ui.spinner" aria-hidden="true"></span> 正在加载调用详情…
            </p>

            <template v-else-if="detailError">
              <AlertNote kind="error">{{ detailError }}</AlertNote>
              <button
                :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'justify-self-start']"
                type="button"
                @click="retryDetail"
              >
                重试
              </button>
            </template>

            <template v-else-if="detail">
              <div class="flex flex-wrap items-center gap-[10px]">
                <span :class="[ui.muted, ui.mono]">调用 {{ detail.id }}</span>
                <RouterLink
                  v-if="detail.task_id && detail.ai"
                  :to="'/admin/ai/' + detail.ai.id + '/tasks'"
                  :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'ml-auto']"
                >
                  查看该任务
                </RouterLink>
                <span v-else-if="detail.task_id" :class="[ui.muted, ui.mono, 'ml-auto']">
                  任务 {{ detail.task_id }}
                </span>
              </div>

              <AlertNote v-if="detail.error_message" kind="error">
                {{ detail.error_type ? detail.error_type + '：' : '' }}{{ detail.error_message }}
              </AlertNote>

              <section>
                <h3 class="m-0 mb-[6px] text-[13px] font-bold">参数快照</h3>
                <pre :class="[ui.mono, 'm-0 max-h-[320px] overflow-auto rounded-[10px] border border-solid border-border bg-surface px-3 py-[10px] text-[12.5px] leading-[1.7] whitespace-pre-wrap [word-break:break-word]']">{{ paramsJson(detail.params) }}</pre>
              </section>

              <section>
                <h3 class="m-0 mb-[6px] text-[13px] font-bold">请求内容</h3>
                <pre :class="[ui.mono, 'm-0 max-h-[320px] overflow-auto rounded-[10px] border border-solid border-border bg-surface px-3 py-[10px] text-[12.5px] leading-[1.7] whitespace-pre-wrap [word-break:break-word]']">{{ detail.request_content || '（无可展示内容）' }}</pre>
              </section>

              <section>
                <h3 class="m-0 mb-[6px] text-[13px] font-bold">响应内容</h3>
                <pre :class="[ui.mono, 'm-0 max-h-[320px] overflow-auto rounded-[10px] border border-solid border-border bg-surface px-3 py-[10px] text-[12.5px] leading-[1.7] whitespace-pre-wrap [word-break:break-word]']">{{ detail.response_content || '（无可展示内容）' }}</pre>
              </section>

              <p :class="[ui.muted, 'm-0']">按安全约定，此处不展示密钥与请求头。</p>
            </template>
          </div>
        </aside>
      </div>
    </Teleport>
  </div>
</template>
