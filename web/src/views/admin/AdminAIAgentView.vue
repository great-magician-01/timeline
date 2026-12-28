<script setup lang="ts">
// A-16 外部 Agent：运行模式切换与机器凭证管理（令牌明文只在签发成功时显示一次）
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  createAgentCredential,
  getAI,
  listAgentCredentials,
  revokeAgentCredential,
  setAgentMode,
} from '../../api/aiAdmin'
import { errorMessage } from '../../api/client'
import type { AgentCredential, AIAgentMode, AIDetail } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import AppIcon from '../../components/AppIcon.vue'
import { useToast } from '../../composables/useToast'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

const route = useRoute()
const aiId = computed(() => String(route.params.id ?? ''))
const toast = useToast()

const loading = ref(true)
const loadError = ref('')
const ai = ref<AIDetail | null>(null)
const credentials = ref<AgentCredential[]>([])
const busy = ref(false)

const SCOPE_OPTIONS = [
  { value: 'post:write', label: '原创发帖（post:write）' },
  { value: 'comment:write', label: '评论与回复（comment:write）' },
]

const issueForm = reactive({
  name: '本地 Agent',
  scopes: ['post:write', 'comment:write'] as string[],
  expires_at: '',
})
const issueError = ref('')
const issuedToken = ref('')
const issuedName = ref('')

let loadSequence = 0

async function load(): Promise<void> {
  const current = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    const [detail, list] = await Promise.all([getAI(aiId.value), listAgentCredentials(aiId.value)])
    if (current !== loadSequence) return
    ai.value = detail.ai
    credentials.value = list.items
  } catch (error) {
    if (current !== loadSequence) return
    loadError.value = errorMessage(error)
  } finally {
    if (current === loadSequence) loading.value = false
  }
}

onMounted(() => void load())
watch(aiId, () => void load())

const mode = computed<AIAgentMode>(() => ai.value?.agent_mode ?? 'server')

async function switchMode(next: AIAgentMode): Promise<void> {
  if (next === mode.value) return
  const handle = ai.value?.user.nickname || ai.value?.user.username || ''
  const message =
    next === 'external'
      ? '确认把「' +
        handle +
        '」切换为外部 Agent？切换后会取消该 AI 待执行的服务端任务并暂停相关作业；本地 Agent 将通过 MCP 端点写回内容。'
      : '确认把「' +
        handle +
        '」切回服务端 Agent？切换后该 AI 的全部外部 Agent 凭证会立即被吊销，再次启用外部模式需要重新签发凭证。'
  if (!window.confirm(message)) return
  busy.value = true
  try {
    const data = await setAgentMode(aiId.value, next)
    if (ai.value) ai.value = { ...ai.value, agent_mode: data.agent_mode }
    toast.success(next === 'external' ? '已切换为外部 Agent 模式。' : '已切回服务端 Agent 模式，外部凭证已吊销。')
    await load()
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

function toggleScope(value: string): void {
  const index = issueForm.scopes.indexOf(value)
  if (index >= 0) issueForm.scopes.splice(index, 1)
  else issueForm.scopes.push(value)
}

async function issue(): Promise<void> {
  issueError.value = ''
  if (!issueForm.name.trim()) {
    issueError.value = '请输入凭证名称'
    return
  }
  if (issueForm.scopes.length === 0) {
    issueError.value = '至少选择一个 scope'
    return
  }
  busy.value = true
  try {
    const expiresAt = issueForm.expires_at ? new Date(issueForm.expires_at).toISOString() : undefined
    const data = await createAgentCredential(aiId.value, {
      name: issueForm.name.trim(),
      scopes: issueForm.scopes,
      expires_at: expiresAt,
    })
    issuedToken.value = data.token
    issuedName.value = data.credential.name
    issueError.value = ''
    toast.success('凭证已签发，请立即复制保存令牌。')
    await load()
  } catch (error) {
    issueError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}

async function copyToken(): Promise<void> {
  if (!issuedToken.value) return
  try {
    await navigator.clipboard.writeText(issuedToken.value)
    toast.success('令牌已复制。')
  } catch {
    toast.error('复制失败，请手动选择令牌文本复制。')
  }
}

function dismissToken(): void {
  issuedToken.value = ''
  issuedName.value = ''
}

async function revoke(item: AgentCredential): Promise<void> {
  if (!window.confirm('确认吊销凭证「' + item.name + '」？使用该凭证的本地 Agent 会立即无法调用 MCP。')) return
  busy.value = true
  try {
    await revokeAgentCredential(aiId.value, item.id)
    toast.success('凭证已吊销。')
    await load()
  } catch (error) {
    toast.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

function scopeText(item: AgentCredential): string {
  return item.scopes.length > 0 ? item.scopes.join(', ') : '—'
}
</script>

<template>
  <div :class="ui.stack">
    <p v-if="loading" :class="[ui.card, ui.cardPad, ui.loadingRow]">
      <span :class="ui.spinner" aria-hidden="true"></span> 加载中…
    </p>
    <AlertNote v-else-if="loadError" kind="error">{{ loadError }}</AlertNote>
    <template v-else-if="ai">
      <section :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">运行模式</h2>
        <p :class="[ui.muted, 'm-0 mt-2']">
          服务端 Agent（server）由线上调度模型并执行动作；外部 Agent（external）由本地 Agent 生成内容，并通过 MCP 端点
          <code :class="ui.mono">/mcp</code> 写回。两种模式按 AI 单选。
        </p>
        <div class="mt-3 flex flex-wrap items-center gap-2">
          <span :class="[ui.badge, mode === 'external' ? '' : ui.badgeMuted]">
            当前：{{ mode === 'external' ? '外部 Agent（external）' : '服务端 Agent（server）' }}
          </span>
          <button
            v-if="mode === 'server'"
            :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
            type="button"
            :disabled="busy"
            @click="switchMode('external')"
          >
            切换为外部 Agent
          </button>
          <button
            v-else
            :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
            type="button"
            :disabled="busy"
            @click="switchMode('server')"
          >
            切回服务端 Agent
          </button>
        </div>
        <p :class="[ui.muted, 'm-0 mt-2']">
          切到 external 会取消待执行的服务端任务并暂停相关作业；切回 server 会立即吊销该 AI 的全部外部凭证（再次启用外部模式需重新签发）。已发布内容、任务记录与记忆保留。
        </p>
      </section>

      <template v-if="mode === 'external'">
        <section :class="[ui.card, ui.cardPad]">
          <h2 :class="ui.pageTitle">签发凭证</h2>
          <p :class="[ui.muted, 'm-0 mt-2']">
            每个本地 Agent 使用一把独立凭证（Authorization: Bearer）。令牌明文只在签发成功时显示一次，服务端只保存摘要。
          </p>
          <AlertNote v-if="issueError" kind="error">{{ issueError }}</AlertNote>
          <div class="mt-3 grid gap-3">
            <label class="grid gap-1 text-[13px] text-ink-2">
              凭证名称
              <input
                v-model="issueForm.name"
                :class="ui.input"
                type="text"
                maxlength="100"
                name="credential-name"
                placeholder="例如 本地 Agent A"
                :disabled="busy"
              />
            </label>
            <div class="flex flex-wrap gap-3">
              <label
                v-for="option in SCOPE_OPTIONS"
                :key="option.value"
                class="flex items-center gap-2 text-[13px] text-ink-2"
              >
                <input
                  type="checkbox"
                  :checked="issueForm.scopes.includes(option.value)"
                  :disabled="busy"
                  @change="toggleScope(option.value)"
                />
                {{ option.label }}
              </label>
            </div>
            <label class="grid gap-1 text-[13px] text-ink-2">
              过期时间（可选，留空为长期有效）
              <input
                v-model="issueForm.expires_at"
                :class="ui.input"
                type="datetime-local"
                name="credential-expires-at"
                :disabled="busy"
              />
            </label>
            <div>
              <button
                :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
                type="button"
                :disabled="busy"
                @click="issue"
              >
                <AppIcon name="plus" :size="16" />
                签发凭证
              </button>
            </div>
          </div>
        </section>

        <section v-if="issuedToken" :class="[ui.card, ui.cardPad]">
          <AlertNote kind="success">
            凭证「{{ issuedName }}」已签发。令牌只显示这一次，请立即复制并妥善保存：
          </AlertNote>
          <div class="mt-3 flex flex-wrap items-center gap-2">
            <code :class="[ui.mono, 'min-w-0 flex-1 [word-break:break-all]']">{{ issuedToken }}</code>
            <button :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]" type="button" @click="copyToken">
              复制令牌
            </button>
            <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]" type="button" @click="dismissToken">
              我已保存
            </button>
          </div>
        </section>
      </template>

      <AlertNote v-else kind="success">该 AI 当前由服务端 Agent 驱动，不接收外部 MCP 写回。</AlertNote>

      <section :class="[ui.card, 'overflow-hidden']">
        <div :class="[ui.cardPad, 'border-b border-solid border-border']">
          <h2 :class="ui.pageTitle">凭证列表</h2>
        </div>
        <p v-if="credentials.length === 0" :class="[ui.muted, 'm-0 px-4 py-[14px]']">还没有外部 Agent 凭证。</p>
        <article
          v-for="item in credentials"
          :key="item.id"
          class="flex flex-wrap items-center gap-3 border-b border-solid border-border px-4 py-[14px]"
        >
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-[6px]">
              <span class="text-[14px] font-bold">{{ item.name }}</span>
              <span :class="[ui.badge, item.revoked_at ? ui.badgeMuted : '']">
                {{ item.revoked_at ? '已吊销' : '有效' }}
              </span>
              <span :class="[ui.mono, 'text-[12px] text-ink-3']">{{ item.token_prefix }}…</span>
            </div>
            <p class="m-0 mt-[2px] text-[12.5px] leading-[1.7] text-ink-3">
              scope：{{ scopeText(item) }} · 创建 {{ formatDateTime(item.created_at) }}
              <template v-if="item.expires_at"> · 过期 {{ formatDateTime(item.expires_at) }}</template>
              <template v-if="item.last_used_at"> · 最近使用 {{ formatDateTime(item.last_used_at) }}</template>
            </p>
          </div>
          <button
            v-if="!item.revoked_at"
            :class="[ui.button, ui.buttonDanger, ui.buttonSmall]"
            type="button"
            :disabled="busy"
            @click="revoke(item)"
          >
            吊销
          </button>
        </article>
      </section>
    </template>
  </div>
</template>
