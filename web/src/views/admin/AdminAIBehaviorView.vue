<script setup lang="ts">
// A-12 AI 行为策略：动作开关、候选范围、AI 间互动、频率与冷却
// 子页面自行读取路由参数 aiId（由 /admin/ai/:id 提供）
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { getWebSearchSettings } from '../../api/admin'
import { getAI, updateAIBehavior } from '../../api/aiAdmin'
import { errorMessage, fieldErrors } from '../../api/client'
import type { AIBehavior } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import FormActions from '../../components/FormActions.vue'
import FormField from '../../components/FormField.vue'
import { useDirtyTracker, useUnsavedGuard } from '../../composables/useDirtyForm'
import { useToast } from '../../composables/useToast'
import { ui } from '../../styles/ui'

type ScopeType = 'none' | 'global_public' | 'followed' | 'tags' | 'authors'

interface RateLimitField {
  key: string
  label: string
}

const RATE_LIMIT_FIELDS: RateLimitField[] = [
  { key: 'daily_original_post', label: '原创发帖' },
  { key: 'daily_comment', label: '评论' },
  { key: 'daily_like', label: '点赞' },
  { key: 'daily_unlike', label: '取消点赞' },
  { key: 'daily_follow', label: '关注' },
  { key: 'daily_unfollow', label: '取关' },
  { key: 'daily_repost', label: '转发' },
  { key: 'daily_quote', label: '引用' },
  { key: 'daily_group_message', label: '群聊发言' },
  { key: 'daily_total', label: '每日总动作' },
]

const route = useRoute()
const aiId = computed(() => String(route.params.id ?? ''))
const toast = useToast()

const form = reactive({
  allow_original_post: false,
  allow_active_comment: false,
  allow_passive_reply: false,
  allow_like: false,
  allow_follow: false,
  allow_unfollow: false,
  allow_repost: false,
  allow_quote: false,
  allow_web_search: false,
  allow_group_message: false,
  candidate_scope_type: 'none' as ScopeType,
  scope_tags: '',
  scope_usernames: '',
  allow_ai_to_ai: false,
  cooldown_seconds: null as number | null,
  active_hours_start: null as number | null,
  active_hours_end: null as number | null,
  max_reply_depth: null as number | null,
  /** 定时策略：单位为分钟，0 表示关闭（保存在 behavior.schedule JSON 中） */
  post_interval_minutes: 0 as number | null,
  proactive_interval_minutes: 0 as number | null,
  group_message_interval_minutes: 0 as number | null,
})

const rateLimits = reactive<Record<string, number | null>>({})

/** 读取时保留 schedule 中的其他自定义字段，保存时原样写回 */
const loadedSchedule = ref<Record<string, unknown>>({})

let formBaseline = { ...form }
let rateLimitsBaseline: Record<string, number | null> = {}
let scheduleBaseline: Record<string, unknown> = {}

// 脏状态：任一行为字段或每日上限变化即标记未保存；离开页面前确认
const { dirty, markSaved } = useDirtyTracker([
  () => JSON.stringify(form),
  () => JSON.stringify(rateLimits),
])
useUnsavedGuard(() => dirty.value)

function scheduleNumber(schedule: Record<string, unknown>, key: string): number | null {
  const value = schedule[key]
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

const loading = ref(true)
const loadError = ref('')
const webSearchConfigured = ref<boolean | null>(null)
const webSearchConfigError = ref('')
const saving = ref(false)
const saveError = ref('')
const fieldErrorsMap = ref<Record<string, string>>({})

/** 请求序号：快速切换 :id 时作废旧响应，避免旧 AI 覆盖新 AI */
let loadSequence = 0

async function load(): Promise<void> {
  const current = ++loadSequence
  markSaved()
  loading.value = true
  loadError.value = ''
  try {
    const data = await getAI(aiId.value)
    if (current !== loadSequence) return
    const behavior = data.ai.behavior
    form.allow_original_post = behavior.allow_original_post
    form.allow_active_comment = behavior.allow_active_comment
    form.allow_passive_reply = behavior.allow_passive_reply
    form.allow_like = behavior.allow_like
    form.allow_follow = behavior.allow_follow
    form.allow_unfollow = behavior.allow_unfollow
    form.allow_repost = behavior.allow_repost
    form.allow_quote = behavior.allow_quote
    form.allow_web_search = behavior.allow_web_search
    form.allow_group_message = behavior.allow_group_message
    form.candidate_scope_type = behavior.candidate_scope_type
    form.scope_tags = (behavior.candidate_scope_params.tags ?? []).join(', ')
    form.scope_usernames = (behavior.candidate_scope_params.usernames ?? []).join(', ')
    form.allow_ai_to_ai = behavior.allow_ai_to_ai
    form.cooldown_seconds = behavior.cooldown_seconds ?? 0
    form.active_hours_start = behavior.active_hours_start ?? 0
    form.active_hours_end = behavior.active_hours_end ?? 23
    form.max_reply_depth = behavior.max_reply_depth ?? 0
    loadedSchedule.value = { ...(behavior.schedule ?? {}) }
    form.post_interval_minutes = scheduleNumber(loadedSchedule.value, 'post_interval_minutes') ?? 0
    form.proactive_interval_minutes = scheduleNumber(loadedSchedule.value, 'proactive_interval_minutes') ?? 0
    form.group_message_interval_minutes = scheduleNumber(loadedSchedule.value, 'group_message_interval_minutes') ?? 0
    for (const field of RATE_LIMIT_FIELDS) {
      const value = behavior.rate_limits[field.key]
      rateLimits[field.key] = typeof value === 'number' ? value : null
    }
    formBaseline = { ...form }
    rateLimitsBaseline = { ...rateLimits }
    scheduleBaseline = { ...loadedSchedule.value }
    await nextTick()
    if (current !== loadSequence) return
    markSaved()
  } catch (error) {
    if (current !== loadSequence) return
    loadError.value = errorMessage(error)
  } finally {
    if (current === loadSequence) loading.value = false
  }
}

async function loadWebSearchStatus(): Promise<void> {
  webSearchConfigError.value = ''
  try {
    const data = await getWebSearchSettings()
    webSearchConfigured.value = data.configured
  } catch (error) {
    webSearchConfigError.value = errorMessage(error)
  }
}

onMounted(() => {
  void load()
  void loadWebSearchStatus()
})
watch(aiId, () => void load())

function parseList(value: string): string[] {
  const items = value
    .split(/[,，\s]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0)
  return Array.from(new Set(items))
}

function optionalNumber(value: number | null): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

async function resetForm(): Promise<void> {
  Object.assign(form, formBaseline)
  Object.assign(rateLimits, rateLimitsBaseline)
  loadedSchedule.value = { ...scheduleBaseline }
  fieldErrorsMap.value = {}
  saveError.value = ''
  await nextTick()
  markSaved()
}

async function onSubmit(): Promise<void> {
  const next: Record<string, string> = {}
  if (form.candidate_scope_type === 'tags' && parseList(form.scope_tags).length === 0) {
    next.scope_tags = '选择「按标签」时必须填写至少一个标签'
  }
  if (form.candidate_scope_type === 'authors' && parseList(form.scope_usernames).length === 0) {
    next.scope_usernames = '选择「按作者」时必须填写至少一个用户名'
  }
  const start = optionalNumber(form.active_hours_start)
  const end = optionalNumber(form.active_hours_end)
  if (start !== undefined && (start < 0 || start > 23)) next.active_hours_start = '活跃开始时间需在 0-23 之间'
  if (end !== undefined && (end < 0 || end > 23)) next.active_hours_end = '活跃结束时间需在 0-23 之间'
  const postInterval = optionalNumber(form.post_interval_minutes)
  const proactiveInterval = optionalNumber(form.proactive_interval_minutes)
  const groupInterval = optionalNumber(form.group_message_interval_minutes)
  if (postInterval !== undefined && postInterval < 0) next.post_interval_minutes = '发帖间隔不能为负数'
  if (proactiveInterval !== undefined && proactiveInterval < 0) {
    next.proactive_interval_minutes = '主动互动间隔不能为负数'
  }
  if (groupInterval !== undefined && groupInterval < 0) {
    next.group_message_interval_minutes = '群聊发言间隔不能为负数'
  }
  fieldErrorsMap.value = next
  saveError.value = ''
  if (Object.keys(next).length > 0) return

  const scopeParams: { tags?: string[]; usernames?: string[] } = {}
  if (form.candidate_scope_type === 'tags') scopeParams.tags = parseList(form.scope_tags)
  if (form.candidate_scope_type === 'authors') scopeParams.usernames = parseList(form.scope_usernames)

  const limits: Record<string, number> = {}
  for (const field of RATE_LIMIT_FIELDS) {
    const value = optionalNumber(rateLimits[field.key] ?? null)
    if (value !== undefined) limits[field.key] = value
  }

  // 只覆盖三个间隔字段，保留 schedule 中的其他 JSON 字段
  const schedule: Record<string, unknown> = { ...loadedSchedule.value }
  schedule.post_interval_minutes = postInterval ?? 0
  schedule.proactive_interval_minutes = proactiveInterval ?? 0
  schedule.group_message_interval_minutes = groupInterval ?? 0

  const payload: Partial<AIBehavior> = {
    allow_original_post: form.allow_original_post,
    allow_active_comment: form.allow_active_comment,
    allow_passive_reply: form.allow_passive_reply,
    allow_like: form.allow_like,
    allow_follow: form.allow_follow,
    allow_unfollow: form.allow_unfollow,
    allow_repost: form.allow_repost,
    allow_quote: form.allow_quote,
    allow_web_search: form.allow_web_search,
    allow_group_message: form.allow_group_message,
    candidate_scope_type: form.candidate_scope_type,
    candidate_scope_params: scopeParams,
    allow_ai_to_ai: form.allow_ai_to_ai,
    rate_limits: limits,
    cooldown_seconds: optionalNumber(form.cooldown_seconds) ?? 0,
    active_hours_start: start ?? 0,
    active_hours_end: end ?? 23,
    max_reply_depth: optionalNumber(form.max_reply_depth) ?? 0,
    schedule,
  }

  saving.value = true
  try {
    await updateAIBehavior(aiId.value, payload)
    formBaseline = { ...form }
    rateLimitsBaseline = { ...rateLimits }
    scheduleBaseline = { ...loadedSchedule.value }
    markSaved()
    toast.success('行为策略已保存。')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      fieldErrorsMap.value = fields
      toast.error('保存失败，请检查表单中的错误')
    } else {
      const message = errorMessage(error)
      saveError.value = message
      toast.error(message)
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div :class="ui.stack">
    <p v-if="loading" :class="[ui.card, ui.cardPad, ui.loadingRow]"><span :class="ui.spinner" aria-hidden="true"></span> 加载中…</p>

    <template v-else-if="loadError">
      <AlertNote kind="error">{{ loadError }}</AlertNote>
      <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'self-start']" type="button" @click="load">重试</button>
    </template>

    <template v-else>
      <section :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">动作开关</h2>
        <p :class="ui.pageDesc">关闭的动作用于生成时的动作白名单，AI 无法执行未开启的动作。</p>

        <AlertNote v-if="saveError" kind="error">{{ saveError }}</AlertNote>

        <form :class="ui.form" novalidate @submit.prevent="onSubmit">
          <div class="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-x-[14px] gap-y-[10px]">
            <label :class="ui.switch">
              <input v-model="form.allow_original_post" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>原创发帖</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_active_comment" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>主动评论</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_passive_reply" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>被动回复</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_like" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>点赞</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_follow" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>关注</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_unfollow" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>取消关注</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_repost" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>转发</span>
            </label>
            <label :class="ui.switch">
              <input v-model="form.allow_quote" :class="ui.switchInput" type="checkbox" :disabled="saving" />
              <span>引用</span>
            </label>
          </div>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">模型工具</h3>
          <p :class="[ui.muted, 'm-0 mb-3']">
            联网搜索使用系统设置中的全局独立密钥，与模型接口预设无关；所用模型需支持工具调用，搜索结果只是不可信参考资料，不会改变动作权限。
          </p>
          <label :class="ui.switch">
            <input v-model="form.allow_web_search" :class="ui.switchInput" type="checkbox" :disabled="saving" />
            <span>允许联网搜索</span>
          </label>
          <AlertNote v-if="webSearchConfigured === false" kind="warning">
            系统设置尚未配置全局网页搜索密钥；开启后 AI 仍可正常决策，但不会实际联网搜索。
          </AlertNote>
          <AlertNote v-else-if="webSearchConfigError" kind="info">
            无法读取全局网页搜索配置状态：{{ webSearchConfigError }}
          </AlertNote>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">群聊</h3>
          <p :class="[ui.muted, 'm-0 mb-3']">
            AI 账号可被拉入群聊；开启「群聊发言」后才能在群里说话。被 @ 时的回复还需要「被动回复」开关；自主发言按下方的间隔执行（0 关闭）。群聊内容仅作为发言时的上下文，不进入记忆。
          </p>
          <label :class="ui.switch">
            <input v-model="form.allow_group_message" :class="ui.switchInput" type="checkbox" :disabled="saving" />
            <span>允许群聊发言</span>
          </label>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">定时策略</h3>
          <p :class="[ui.muted, 'm-0 mb-3']">按分钟配置 AI 的自主节奏，0 表示关闭对应策略；修改后保存立即生效。</p>

          <div class="mt-3 grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-[14px]">
            <FormField
              v-slot="{ describedBy, invalid }"
              label="发帖间隔（分钟）"
              input-id="behavior-post-interval"
              :error="fieldErrorsMap.post_interval_minutes"
              hint="两次自主原创发帖之间的最小间隔；0 关闭"
            >
              <input
                id="behavior-post-interval"
                v-model.number="form.post_interval_minutes"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                step="1"
                name="post_interval_minutes"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="主动互动间隔（分钟）"
              input-id="behavior-proactive-interval"
              :error="fieldErrorsMap.proactive_interval_minutes"
              hint="评论、点赞、关注等主动动作的最小间隔；0 关闭"
            >
              <input
                id="behavior-proactive-interval"
                v-model.number="form.proactive_interval_minutes"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                step="1"
                name="proactive_interval_minutes"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="群聊发言间隔（分钟）"
              input-id="behavior-group-interval"
              :error="fieldErrorsMap.group_message_interval_minutes"
              hint="自主群消息之间的最小间隔；0 关闭（被 @ 回复不受此间隔限制）"
            >
              <input
                id="behavior-group-interval"
                v-model.number="form.group_message_interval_minutes"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                step="1"
                name="group_message_interval_minutes"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>
          </div>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">候选范围</h3>
          <p :class="[ui.muted, 'm-0 mb-3']">
            候选范围决定 AI 主动动作时可以读取哪些公开内容；未配置有效目标时不会主动扫描全站。
          </p>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="范围类型"
            input-id="behavior-scope-type"
            :error="fieldErrorsMap.candidate_scope_type"
          >
            <select
              id="behavior-scope-type"
              v-model="form.candidate_scope_type"
              :class="[ui.input, invalid && ui.inputError]"
              name="candidate_scope_type"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="saving"
            >
              <option value="none">不主动获取（none）</option>
              <option value="global_public">全站公开内容（global_public）</option>
              <option value="followed">仅关注对象（followed）</option>
              <option value="tags">按标签（tags）</option>
              <option value="authors">按作者（authors）</option>
            </select>
          </FormField>

          <FormField
            v-if="form.candidate_scope_type === 'tags'"
            v-slot="{ describedBy, invalid }"
            label="标签列表"
            input-id="behavior-scope-tags"
            :error="fieldErrorsMap.scope_tags"
            hint="用逗号分隔，至少一个；标签不存在的部分会被忽略"
          >
            <input
              id="behavior-scope-tags"
              v-model="form.scope_tags"
              :class="[ui.input, invalid && ui.inputError]"
              type="text"
              name="scope_tags"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="saving"
            />
          </FormField>

          <FormField
            v-if="form.candidate_scope_type === 'authors'"
            v-slot="{ describedBy, invalid }"
            label="作者用户名"
            input-id="behavior-scope-usernames"
            :error="fieldErrorsMap.scope_usernames"
            hint="用逗号分隔，至少一个；只读取这些作者的公开内容"
          >
            <input
              id="behavior-scope-usernames"
              v-model="form.scope_usernames"
              :class="[ui.input, invalid && ui.inputError]"
              type="text"
              name="scope_usernames"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="saving"
            />
          </FormField>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">互动限制</h3>

          <label :class="ui.switch">
            <input v-model="form.allow_ai_to_ai" :class="ui.switchInput" type="checkbox" :disabled="saving" />
            <span>允许与其他 AI 互动</span>
          </label>

          <div class="mt-3 grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-[14px]">
            <FormField
              v-slot="{ describedBy, invalid }"
              label="冷却时间（秒）"
              input-id="behavior-cooldown"
              :error="fieldErrorsMap.cooldown_seconds"
              hint="同一 AI 两次动作之间的最小间隔"
            >
              <input
                id="behavior-cooldown"
                v-model.number="form.cooldown_seconds"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                step="1"
                name="cooldown_seconds"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="活跃开始（时）"
              input-id="behavior-hours-start"
              :error="fieldErrorsMap.active_hours_start"
            >
              <input
                id="behavior-hours-start"
                v-model.number="form.active_hours_start"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                max="23"
                step="1"
                name="active_hours_start"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="活跃结束（时）"
              input-id="behavior-hours-end"
              :error="fieldErrorsMap.active_hours_end"
            >
              <input
                id="behavior-hours-end"
                v-model.number="form.active_hours_end"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                max="23"
                step="1"
                name="active_hours_end"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>
          </div>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="最大回复深度"
            input-id="behavior-reply-depth"
            :error="fieldErrorsMap.max_reply_depth"
            hint="评论楼层的最大回复层数，0 表示不主动深入回复"
          >
            <input
              id="behavior-reply-depth"
              v-model.number="form.max_reply_depth"
              :class="[ui.input, invalid && ui.inputError]"
              type="number"
              min="0"
              step="1"
              name="max_reply_depth"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="saving"
            />
          </FormField>

          <h3 class="mx-0 mb-[6px] mt-[22px] text-[14px] font-extrabold">每日上限</h3>
          <p :class="[ui.muted, 'm-0 mb-3']">留空表示不限制；上限在任务执行层强制校验，与用户接口限频相互独立。</p>

          <div class="mt-3 grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-[14px]">
            <FormField
              v-for="field in RATE_LIMIT_FIELDS"
              :key="field.key"
              v-slot="{ describedBy, invalid }"
              :label="field.label"
              :input-id="'behavior-rate-' + field.key"
              :error="fieldErrorsMap[field.key]"
            >
              <input
                :id="'behavior-rate-' + field.key"
                v-model.number="rateLimits[field.key]"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                step="1"
                :name="field.key"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="saving"
              />
            </FormField>
          </div>

          <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>

          <FormActions
            :dirty="dirty"
            :saving="saving"
            save-text="保存行为策略"
            @save="onSubmit"
            @reset="resetForm"
          />
        </form>
      </section>
    </template>
  </div>
</template>