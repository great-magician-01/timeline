<script setup lang="ts">
// A-07 模型接口预设：OpenAI 兼容接口的增删改查与连接测试
// 安全约定：任何位置都不显示完整 API Key，接口只返回掩码。
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { createProvider, deleteProvider, listProviders, testProvider, updateProvider } from '../../api/aiAdmin'
import { errorMessage, fieldErrors } from '../../api/client'
import type { ModelProvider, ProviderTestResult } from '../../api/types'
import AppIcon from '../../components/AppIcon.vue'
import DataTable from '../../components/DataTable.vue'
import type { TableColumn } from '../../components/DataTable.vue'
import FormField from '../../components/FormField.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useCursorList } from '../../composables/useCursorList'
import { useListQuery } from '../../composables/useListQuery'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

type ProviderFilters = {
  q?: string
  status?: 'enabled' | 'disabled'
}

interface TestState {
  testing: boolean
  result: ProviderTestResult | null
  error: string
}

const COLUMNS: TableColumn[] = [
  { key: 'name', label: '名称' },
  { key: 'base_url', label: 'Base URL' },
  { key: 'model', label: '默认模型' },
  { key: 'key', label: '密钥' },
  { key: 'status', label: '状态' },
  { key: 'ai_count', label: '关联 AI', align: 'right' },
  { key: 'test', label: '连接测试' },
]

// 筛选条件同步到地址栏（?q=&status=），刷新与回退都能保留
const { filters, apply, reset, hasActive } = useListQuery({ q: '', status: '' })

const {
  items,
  loading,
  loadingMore,
  hasMore,
  error: listError,
  loaded,
  reload,
  loadMore,
  prepend,
} = useCursorList<ModelProvider, ProviderFilters>({
  fetch: (params) => listProviders(params),
  params: () => ({
    q: filters.q.trim() || undefined,
    status: (filters.status || undefined) as 'enabled' | 'disabled' | undefined,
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

const { confirm } = useConfirm()
const toast = useToast()

/** 判断预设是否仍符合当前筛选；用于增改后决定就地更新还是移除 */
function providerMatchesFilters(provider: ModelProvider): boolean {
  if (filters.status === 'enabled' && !provider.is_enabled) return false
  if (filters.status === 'disabled' && provider.is_enabled) return false
  const q = filters.q.trim().toLowerCase()
  if (q && !provider.name.toLowerCase().includes(q)) return false
  return true
}

function applyProviderUpdate(provider: ModelProvider): void {
  if (!providerMatchesFilters(provider)) {
    items.value = items.value.filter((item) => item.id !== provider.id)
    return
  }
  items.value = items.value.map((item) => (item.id === provider.id ? provider : item))
}

// ---------- 新建预设 ----------
const showCreate = ref(false)
const createForm = reactive({ name: '', base_url: '', api_key: '', default_model: '' })
const createErrors = ref<Record<string, string>>({})
const creating = ref(false)

function resetCreateForm(): void {
  createForm.name = ''
  createForm.base_url = ''
  createForm.api_key = ''
  createForm.default_model = ''
  createErrors.value = {}
}

async function onCreate(): Promise<void> {
  const next: Record<string, string> = {}
  if (!createForm.name.trim()) next.name = '请输入预设名称'
  if (!createForm.base_url.trim()) {
    next.base_url = '请输入 Base URL'
  } else if (!/^https?:\/\//i.test(createForm.base_url.trim())) {
    next.base_url = 'Base URL 需以 http:// 或 https:// 开头'
  }
  if (!createForm.api_key.trim()) next.api_key = '请输入 API Key'
  if (!createForm.default_model.trim()) next.default_model = '请输入默认模型'
  createErrors.value = next
  if (Object.keys(next).length > 0) return

  creating.value = true
  try {
    const result = await createProvider({
      name: createForm.name.trim(),
      base_url: createForm.base_url.trim(),
      api_key: createForm.api_key.trim(),
      default_model: createForm.default_model.trim(),
    })
    resetCreateForm()
    showCreate.value = false
    if (providerMatchesFilters(result.provider)) prepend(result.provider)
    toast.success('预设已创建', { description: '密钥只提交给后端保存，页面不会回显。' })
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) createErrors.value = fields
    else toast.error(errorMessage(error))
  } finally {
    creating.value = false
  }
}

// ---------- 编辑预设 ----------
const editingId = ref<string | null>(null)
const editForm = reactive({ name: '', base_url: '', default_model: '', api_key: '', is_enabled: true })
const editErrors = ref<Record<string, string>>({})
const savingEdit = ref(false)

const editingProvider = computed<ModelProvider | null>(
  () => items.value.find((item) => item.id === editingId.value) ?? null,
)
const editSection = ref<HTMLElement | null>(null)

function startEdit(provider: ModelProvider): void {
  editingId.value = provider.id
  editForm.name = provider.name
  editForm.base_url = provider.base_url
  editForm.default_model = provider.default_model
  editForm.api_key = ''
  editForm.is_enabled = provider.is_enabled
  editErrors.value = {}
  void nextTick(() => editSection.value?.scrollIntoView?.({ block: 'nearest' }))
}

function cancelEdit(): void {
  editingId.value = null
  editErrors.value = {}
}

async function onSaveEdit(): Promise<void> {
  const provider = editingProvider.value
  if (!provider) return
  const next: Record<string, string> = {}
  if (!editForm.name.trim()) next.name = '请输入预设名称'
  if (!editForm.base_url.trim()) {
    next.base_url = '请输入 Base URL'
  } else if (!/^https?:\/\//i.test(editForm.base_url.trim())) {
    next.base_url = 'Base URL 需以 http:// 或 https:// 开头'
  }
  if (!editForm.default_model.trim()) next.default_model = '请输入默认模型'
  editErrors.value = next
  if (Object.keys(next).length > 0) return

  savingEdit.value = true
  try {
    const result = await updateProvider(provider.id, {
      name: editForm.name.trim(),
      base_url: editForm.base_url.trim(),
      default_model: editForm.default_model.trim(),
      is_enabled: editForm.is_enabled,
      // 留空表示不变更既有密钥
      ...(editForm.api_key.trim() ? { api_key: editForm.api_key.trim() } : {}),
    })
    editingId.value = null
    applyProviderUpdate(result.provider)
    toast.success('预设已更新')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) editErrors.value = fields
    else toast.error(errorMessage(error))
  } finally {
    savingEdit.value = false
  }
}

// ---------- 连接测试 / 删除 ----------
const testStates = ref<Record<string, TestState>>({})
const busyId = ref<string | null>(null)

function testStateOf(id: string): TestState | undefined {
  return testStates.value[id]
}

async function onTest(provider: ModelProvider): Promise<void> {
  testStates.value[provider.id] = { testing: true, result: null, error: '' }
  try {
    const result = await testProvider(provider.id)
    testStates.value[provider.id] = { testing: false, result, error: '' }
  } catch (error) {
    testStates.value[provider.id] = { testing: false, result: null, error: errorMessage(error) }
  }
}

async function onDelete(provider: ModelProvider): Promise<void> {
  const confirmed = await confirm({
    title: '删除预设「' + provider.name + '」？',
    description: '删除为逻辑删除；已有 AI 引用该预设时后端会拒绝，需要先停用并迁移关联 AI。',
    confirmText: '删除预设',
    danger: true,
    icon: 'trash',
  })
  if (!confirmed) return
  busyId.value = provider.id
  try {
    await deleteProvider(provider.id)
    items.value = items.value.filter((item) => item.id !== provider.id)
    if (editingId.value === provider.id) editingId.value = null
    toast.success('预设「' + provider.name + '」已删除')
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busyId.value = null
  }
}

function modelPreview(result: ProviderTestResult | null): string {
  if (!result?.models || result.models.length === 0) return ''
  const head = result.models.slice(0, 3).join('、')
  return result.models.length > 3 ? head + ' 等 ' + result.models.length + ' 个模型' : head
}
</script>

<template>
  <div :class="ui.stack">
    <section :class="[ui.card, ui.cardPad]">
      <div class="flex items-start gap-3">
        <div>
          <h2 :class="ui.pageTitle">模型接口预设</h2>
          <p :class="ui.pageDesc">维护 OpenAI 兼容接口地址与密钥；密钥仅以掩码展示，不提供查看明文入口。</p>
        </div>
        <button :class="[ui.button, ui.buttonPrimary, ui.buttonSmall, 'ml-auto']" type="button" @click="showCreate = !showCreate">
          <AppIcon :name="showCreate ? 'chevron-down' : 'plus'" :size="16" />
          {{ showCreate ? '收起新建表单' : '新建预设' }}
        </button>
      </div>

      <form v-if="showCreate" :class="ui.form" novalidate @submit.prevent="onCreate">
        <FormField label="预设名称" input-id="provider-name" :error="createErrors.name" hint="例如「内部网关」「生产 OpenAI」">
          <input
            id="provider-name"
            v-model="createForm.name"
            :class="ui.input"
            type="text"
            name="name"
            placeholder="预设名称"
            :disabled="creating"
          />
        </FormField>

        <FormField
          label="Base URL"
          input-id="provider-base-url"
          :error="createErrors.base_url"
          hint="不含 /v1 之外的自定义路径；需以 http:// 或 https:// 开头"
        >
          <input
            id="provider-base-url"
            v-model="createForm.base_url"
            :class="ui.input"
            type="url"
            name="base_url"
            placeholder="https://api.example.com/v1"
            :disabled="creating"
          />
        </FormField>

        <FormField
          label="API Key"
          input-id="provider-api-key"
          :error="createErrors.api_key"
          hint="仅保存在后端；创建后页面只显示掩码，不会回显明文"
        >
          <input
            id="provider-api-key"
            v-model="createForm.api_key"
            :class="ui.input"
            type="password"
            name="api_key"
            autocomplete="off"
            placeholder="sk-..."
            :disabled="creating"
          />
        </FormField>

        <FormField label="默认模型" input-id="provider-default-model" :error="createErrors.default_model">
          <input
            id="provider-default-model"
            v-model="createForm.default_model"
            :class="ui.input"
            type="text"
            name="default_model"
            placeholder="gpt-4o-mini"
            :disabled="creating"
          />
        </FormField>

        <div class="flex flex-wrap gap-[6px]">
          <button :class="[ui.button, ui.buttonPrimary]" type="submit" :disabled="creating">
            <span v-if="creating" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
            {{ creating ? '创建中…' : '创建预设' }}
          </button>
          <button :class="[ui.button, ui.buttonSecondary]" type="button" :disabled="creating" @click="resetCreateForm">
            清空
          </button>
        </div>
      </form>
    </section>

    <section v-if="editingProvider" ref="editSection" :class="[ui.card, ui.cardPad]">
      <div class="flex flex-wrap items-start gap-2">
        <div>
          <h3 class="m-0 text-[14.5px] font-bold">编辑预设：{{ editingProvider.name }}</h3>
          <p :class="ui.pageDesc">API Key 留空表示不变更既有密钥；保存后页面只显示掩码。</p>
        </div>
        <button
          :class="[ui.button, ui.buttonGhost, ui.buttonSmall, 'ml-auto']"
          type="button"
          :disabled="savingEdit"
          @click="cancelEdit"
        >
          收起编辑
        </button>
      </div>

      <form class="mt-4 max-w-[620px]" novalidate @submit.prevent="onSaveEdit">
        <div class="grid grid-cols-[repeat(auto-fit,minmax(240px,1fr))] gap-x-[14px]">
          <FormField label="名称" input-id="edit-name" :error="editErrors.name">
            <input
              id="edit-name"
              v-model="editForm.name"
              :class="ui.input"
              type="text"
              name="edit_name"
              :disabled="savingEdit"
            />
          </FormField>

          <FormField label="Base URL" input-id="edit-base-url" :error="editErrors.base_url">
            <input
              id="edit-base-url"
              v-model="editForm.base_url"
              :class="ui.input"
              type="url"
              name="edit_base_url"
              :disabled="savingEdit"
            />
          </FormField>

          <FormField label="默认模型" input-id="edit-default-model" :error="editErrors.default_model">
            <input
              id="edit-default-model"
              v-model="editForm.default_model"
              :class="ui.input"
              type="text"
              name="edit_default_model"
              :disabled="savingEdit"
            />
          </FormField>

          <FormField
            label="API Key"
            input-id="edit-api-key"
            :error="editErrors.api_key"
            hint="留空表示不变更既有密钥"
          >
            <input
              id="edit-api-key"
              v-model="editForm.api_key"
              :class="ui.input"
              type="password"
              name="edit_api_key"
              autocomplete="off"
              placeholder="留空不修改"
              :disabled="savingEdit"
            />
          </FormField>
        </div>

        <label :class="ui.switch">
          <input v-model="editForm.is_enabled" :class="ui.switchInput" type="checkbox" :disabled="savingEdit" />
          <span>{{ editForm.is_enabled ? '启用该预设' : '停用该预设' }}</span>
        </label>

        <div class="mt-[14px] flex flex-wrap gap-[6px]">
          <button :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]" type="submit" :disabled="savingEdit">
            <span v-if="savingEdit" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
            {{ savingEdit ? '保存中…' : '保存修改' }}
          </button>
          <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]" type="button" :disabled="savingEdit" @click="cancelEdit">
            取消
          </button>
        </div>

        <p :class="[ui.muted, 'm-0 mt-3']">创建于 {{ formatDateTime(editingProvider.created_at) }}</p>
      </form>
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
            placeholder="搜索预设名称"
            aria-label="搜索预设名称"
          />
        </div>
        <select v-model="filters.status" :class="[ui.input, ui.filterSelect]" aria-label="启用状态筛选">
          <option value="">全部状态</option>
          <option value="enabled">已启用</option>
          <option value="disabled">已停用</option>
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
        <span v-if="column.key === 'name'" class="block min-w-[140px]">
          <span class="font-bold">{{ item.name }}</span>
          <span :class="[ui.mono, 'block max-w-[150px] overflow-hidden text-ellipsis whitespace-nowrap text-[11.5px] text-ink-3']">{{ item.id }}</span>
          <span v-if="item.ai_count > 0" class="mt-[2px] block text-[11.5px] text-ink-3">
            已有 {{ item.ai_count }} 个 AI 关联，删除会被后端拒绝。
          </span>
        </span>
        <span
          v-else-if="column.key === 'base_url'"
          :class="[ui.mono, 'block max-w-[260px] text-[12.5px] [word-break:break-all]']"
        >{{ item.base_url }}</span>
        <span v-else-if="column.key === 'model'" :class="ui.mono">{{ item.default_model }}</span>
        <span v-else-if="column.key === 'key'" :class="[ui.mono, ui.muted]">{{ item.api_key_masked || '未设置' }}</span>
        <span v-else-if="column.key === 'status'" :class="[ui.badge, item.is_enabled ? '' : ui.badgeMuted]">
          {{ item.is_enabled ? '已启用' : '已停用' }}
        </span>
        <span v-else-if="column.key === 'ai_count'" :class="ui.mono">{{ item.ai_count }}</span>
        <span v-else-if="column.key === 'test'" class="block max-w-[280px] text-[12.5px] leading-[1.6] [word-break:break-word]">
          <span v-if="testStateOf(item.id)?.testing" :class="[ui.muted, 'inline-flex items-center gap-[6px]']">
            <span :class="ui.spinner" aria-hidden="true"></span> 测试中…
          </span>
          <template v-else-if="testStateOf(item.id)?.result">
            <span v-if="testStateOf(item.id)?.result?.ok" class="text-green">
              连接正常 · {{ testStateOf(item.id)?.result?.latency_ms }} ms
              <span
                v-if="modelPreview(testStateOf(item.id)?.result ?? null)"
                class="mt-[2px] block text-[11.5px] text-ink-3"
              >
                {{ modelPreview(testStateOf(item.id)?.result ?? null) }}
              </span>
            </span>
            <span v-else class="text-red">
              连接失败：{{ testStateOf(item.id)?.result?.error || '未返回错误详情' }}
            </span>
          </template>
          <span v-else-if="testStateOf(item.id)?.error" class="text-red">{{ testStateOf(item.id)?.error }}</span>
          <span v-else :class="ui.muted">—</span>
        </span>
      </template>

      <template #actions="{ item }">
        <div class="flex flex-wrap gap-[6px]">
          <button
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            type="button"
            @click="editingId === item.id ? cancelEdit() : startEdit(item)"
          >
            {{ editingId === item.id ? '收起编辑' : '编辑' }}
          </button>
          <button
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            type="button"
            :disabled="testStateOf(item.id)?.testing === true"
            @click="onTest(item)"
          >
            {{ testStateOf(item.id)?.testing ? '测试中…' : '测试连接' }}
          </button>
          <button
            :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
            type="button"
            :disabled="busyId === item.id"
            @click="onDelete(item)"
          >
            {{ busyId === item.id ? '删除中…' : '删除' }}
          </button>
        </div>
      </template>

      <template #empty>还没有匹配的模型接口预设；调整筛选条件，或先创建一个 OpenAI 兼容预设。</template>
    </DataTable>
  </div>
</template>
