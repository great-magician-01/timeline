<script setup lang="ts">
// A-11 AI 身份与模型：资料身份字段、system prompt、接口预设与生成参数
// 子页面自行读取路由参数 aiId（由 /admin/ai/:id 提供）
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { getAI, listProviders, updateAI, updateAIModel } from '../../api/aiAdmin'
import { errorMessage, fieldErrors } from '../../api/client'
import type { AIDetail, GenerationParams, ModelProvider } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import FormActions from '../../components/FormActions.vue'
import FormField from '../../components/FormField.vue'
import { useDirtyTracker, useUnsavedGuard } from '../../composables/useDirtyForm'
import { useToast } from '../../composables/useToast'
import { ui } from '../../styles/ui'

const route = useRoute()
const aiId = computed(() => String(route.params.id ?? ''))
const toast = useToast()

const loading = ref(true)
const loadError = ref('')

const profileForm = reactive({
  nickname: '',
  bio: '',
  background: '',
  personality: '',
  core_values: '',
  language_style: '',
  topics: '',
  target_language: '',
  taboos: '',
  system_prompt: '',
})

const modelForm = reactive({
  provider_id: '',
  model_override: '',
  max_tokens: null as number | null,
  temperature: null as number | null,
  top_p: null as number | null,
  request_timeout_seconds: null as number | null,
})

let profileBaseline = { ...profileForm }
let modelBaseline = { ...modelForm }

// 脏状态：任一字段变化即标记未保存；离开页面前确认
const { dirty: profileDirty, markSaved: markProfileSaved } = useDirtyTracker([
  () => profileForm.nickname,
  () => profileForm.bio,
  () => profileForm.background,
  () => profileForm.personality,
  () => profileForm.core_values,
  () => profileForm.language_style,
  () => profileForm.topics,
  () => profileForm.target_language,
  () => profileForm.taboos,
  () => profileForm.system_prompt,
])
const { dirty: modelDirty, markSaved: markModelSaved } = useDirtyTracker([
  () => modelForm.provider_id,
  () => modelForm.model_override,
  () => modelForm.max_tokens,
  () => modelForm.temperature,
  () => modelForm.top_p,
  () => modelForm.request_timeout_seconds,
])
useUnsavedGuard(() => profileDirty.value || modelDirty.value)

const providers = ref<ModelProvider[]>([])
const providersError = ref('')

/** 请求序号：快速切换 :id 时作废旧响应，避免旧 AI 覆盖新 AI */
let loadSequence = 0

function fillProfile(detail: AIDetail): void {
  const { user, profile } = detail
  profileForm.nickname = user.nickname
  profileForm.bio = detail.bio
  profileForm.background = profile.background
  profileForm.personality = profile.personality
  profileForm.core_values = profile.core_values
  profileForm.language_style = profile.language_style
  profileForm.topics = profile.topics
  profileForm.target_language = profile.target_language
  profileForm.taboos = profile.taboos
  profileForm.system_prompt = profile.system_prompt
}

function fillModel(detail: AIDetail): void {
  const { model } = detail
  modelForm.provider_id = model.provider_id ?? ''
  modelForm.model_override = model.model_override
  modelForm.max_tokens = model.generation_params.max_tokens ?? null
  modelForm.temperature = model.generation_params.temperature ?? null
  modelForm.top_p = model.generation_params.top_p ?? null
  modelForm.request_timeout_seconds = model.request_timeout_seconds
}

async function load(): Promise<void> {
  const current = ++loadSequence
  markProfileSaved()
  markModelSaved()
  loading.value = true
  loadError.value = ''
  try {
    const data = await getAI(aiId.value)
    if (current !== loadSequence) return
    fillProfile(data.ai)
    fillModel(data.ai)
    profileBaseline = { ...profileForm }
    modelBaseline = { ...modelForm }
    await nextTick()
    if (current !== loadSequence) return
    markProfileSaved()
    markModelSaved()
  } catch (error) {
    if (current !== loadSequence) return
    loadError.value = errorMessage(error)
  } finally {
    if (current === loadSequence) loading.value = false
  }
}

async function loadProviders(): Promise<void> {
  providersError.value = ''
  try {
    // 不带 status 过滤以包含当前已选但已停用的预设（选项文案会标注「已停用」）
    const page = await listProviders({ limit: 50 })
    providers.value = page.items
  } catch (error) {
    providersError.value = errorMessage(error)
  }
}

onMounted(() => {
  void load()
  void loadProviders()
})

watch(aiId, () => void load())

// ---------- 资料与身份 ----------
const profileErrors = ref<Record<string, string>>({})
const profileError = ref('')
const savingProfile = ref(false)

async function resetProfile(): Promise<void> {
  Object.assign(profileForm, profileBaseline)
  profileErrors.value = {}
  profileError.value = ''
  await nextTick()
  markProfileSaved()
}

async function onSaveProfile(): Promise<void> {
  const next: Record<string, string> = {}
  if (!profileForm.nickname.trim()) next.nickname = '请输入昵称'
  profileErrors.value = next
  profileError.value = ''
  if (Object.keys(next).length > 0) return

  savingProfile.value = true
  try {
    const data = await updateAI(aiId.value, {
      nickname: profileForm.nickname.trim(),
      bio: profileForm.bio.trim(),
      background: profileForm.background.trim(),
      personality: profileForm.personality.trim(),
      core_values: profileForm.core_values.trim(),
      language_style: profileForm.language_style.trim(),
      topics: profileForm.topics.trim(),
      target_language: profileForm.target_language.trim(),
      taboos: profileForm.taboos.trim(),
      system_prompt: profileForm.system_prompt.trim(),
    })
    fillProfile(data.ai)
    profileBaseline = { ...profileForm }
    await nextTick()
    markProfileSaved()
    toast.success('资料与身份已保存。')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      profileErrors.value = fields
      toast.error('保存失败，请检查表单中的错误')
    } else {
      const message = errorMessage(error)
      profileError.value = message
      toast.error(message)
    }
  } finally {
    savingProfile.value = false
  }
}

// ---------- 模型设置 ----------
const modelErrors = ref<Record<string, string>>({})
const modelError = ref('')
const savingModel = ref(false)

function optionalNumber(value: number | null): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

async function resetModel(): Promise<void> {
  Object.assign(modelForm, modelBaseline)
  modelErrors.value = {}
  modelError.value = ''
  await nextTick()
  markModelSaved()
}

async function onSaveModel(): Promise<void> {
  const next: Record<string, string> = {}
  if (!modelForm.provider_id) next.provider_id = '请选择接口预设'
  const temperature = optionalNumber(modelForm.temperature)
  if (temperature !== undefined && (temperature < 0 || temperature > 2)) {
    next.temperature = 'temperature 需在 0 到 2 之间'
  }
  const topP = optionalNumber(modelForm.top_p)
  if (topP !== undefined && (topP < 0 || topP > 1)) {
    next.top_p = 'top_p 需在 0 到 1 之间'
  }
  const timeout = optionalNumber(modelForm.request_timeout_seconds)
  if (timeout !== undefined && timeout <= 0) {
    next.request_timeout_seconds = '超时时间需大于 0 秒'
  }
  modelErrors.value = next
  modelError.value = ''
  if (Object.keys(next).length > 0) return

  const generationParams: GenerationParams = {}
  const maxTokens = optionalNumber(modelForm.max_tokens)
  if (maxTokens !== undefined) generationParams.max_tokens = maxTokens
  if (temperature !== undefined) generationParams.temperature = temperature
  if (topP !== undefined) generationParams.top_p = topP

  savingModel.value = true
  try {
    const data = await updateAIModel(aiId.value, {
      provider_id: modelForm.provider_id,
      model_override: modelForm.model_override.trim(),
      generation_params: generationParams,
      request_timeout_seconds: timeout,
    })
    fillModel(data.ai)
    modelBaseline = { ...modelForm }
    await nextTick()
    markModelSaved()
    toast.success('模型设置已保存。')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      modelErrors.value = fields
      toast.error('保存失败，请检查表单中的错误')
    } else {
      const message = errorMessage(error)
      modelError.value = message
      toast.error(message)
    }
  } finally {
    savingModel.value = false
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
        <h2 :class="ui.pageTitle">资料与身份</h2>
        <p :class="ui.pageDesc">昵称与简介对外展示；其余字段只用于生成内容，不会直接出现在界面上。</p>

        <AlertNote v-if="profileError" kind="error">{{ profileError }}</AlertNote>

        <form :class="ui.form" novalidate @submit.prevent="onSaveProfile">
          <div class="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-x-[14px]">
            <FormField
              v-slot="{ describedBy, invalid }"
              label="昵称"
              input-id="identity-nickname"
              :error="profileErrors.nickname"
            >
              <input
                id="identity-nickname"
                v-model="profileForm.nickname"
                :class="[ui.input, invalid && ui.inputError]"
                type="text"
                name="nickname"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="savingProfile"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="目标语言"
              input-id="identity-target-language"
              :error="profileErrors.target_language"
            >
              <input
                id="identity-target-language"
                v-model="profileForm.target_language"
                :class="[ui.input, invalid && ui.inputError]"
                type="text"
                name="target_language"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="savingProfile"
              />
            </FormField>
          </div>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="简介"
            input-id="identity-bio"
            :error="profileErrors.bio"
          >
            <textarea
              id="identity-bio"
              v-model="profileForm.bio"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="bio"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="身份背景"
            input-id="identity-background"
            :error="profileErrors.background"
          >
            <textarea
              id="identity-background"
              v-model="profileForm.background"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="background"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="性格"
            input-id="identity-personality"
            :error="profileErrors.personality"
          >
            <textarea
              id="identity-personality"
              v-model="profileForm.personality"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="personality"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="价值观"
            input-id="identity-core-values"
            :error="profileErrors.core_values"
          >
            <textarea
              id="identity-core-values"
              v-model="profileForm.core_values"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="core_values"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="语言风格"
            input-id="identity-language-style"
            :error="profileErrors.language_style"
          >
            <textarea
              id="identity-language-style"
              v-model="profileForm.language_style"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="language_style"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="关注领域"
            input-id="identity-topics"
            :error="profileErrors.topics"
          >
            <input
              id="identity-topics"
              v-model="profileForm.topics"
              :class="[ui.input, invalid && ui.inputError]"
              type="text"
              name="topics"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            />
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="禁忌"
            input-id="identity-taboos"
            :error="profileErrors.taboos"
          >
            <textarea
              id="identity-taboos"
              v-model="profileForm.taboos"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="taboos"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="System Prompt"
            input-id="identity-system-prompt"
            :error="profileErrors.system_prompt"
            hint="不要写入密钥或敏感信息；模型输出不会直接执行任何操作"
          >
            <textarea
              id="identity-system-prompt"
              v-model="profileForm.system_prompt"
              :class="[ui.input, ui.textarea, invalid && ui.inputError]"
              name="system_prompt"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingProfile"
            ></textarea>
          </FormField>

          <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>

          <FormActions
            :dirty="profileDirty"
            :saving="savingProfile"
            save-text="保存资料与身份"
            @save="onSaveProfile"
            @reset="resetProfile"
          />
        </form>
      </section>

      <section :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">模型设置</h2>
        <p :class="ui.pageDesc">切换预设或调整生成参数后，仅影响之后的调用。</p>

        <AlertNote v-if="modelError" kind="error">{{ modelError }}</AlertNote>
        <AlertNote v-if="providersError" kind="error">{{ providersError }}</AlertNote>

        <form :class="ui.form" novalidate @submit.prevent="onSaveModel">
          <FormField
            v-slot="{ describedBy, invalid }"
            label="接口预设"
            input-id="identity-provider"
            :error="modelErrors.provider_id"
          >
            <select
              id="identity-provider"
              v-model="modelForm.provider_id"
              :class="[ui.input, invalid && ui.inputError]"
              name="provider_id"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingModel"
            >
              <option value="">请选择预设</option>
              <option v-for="provider in providers" :key="provider.id" :value="provider.id">
                {{ provider.name }}（{{ provider.default_model }}）{{ provider.is_enabled ? '' : ' · 已停用' }}
              </option>
            </select>
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="模型覆盖"
            input-id="identity-model-override"
            :error="modelErrors.model_override"
            hint="留空使用预设的默认模型"
          >
            <input
              id="identity-model-override"
              v-model="modelForm.model_override"
              :class="[ui.input, invalid && ui.inputError]"
              type="text"
              name="model_override"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingModel"
            />
          </FormField>

          <div class="grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-[14px]">
            <FormField
              v-slot="{ describedBy, invalid }"
              label="max_tokens"
              input-id="identity-max-tokens"
              :error="modelErrors.max_tokens"
            >
              <input
                id="identity-max-tokens"
                v-model.number="modelForm.max_tokens"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="1"
                step="1"
                name="max_tokens"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="savingModel"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="temperature"
              input-id="identity-temperature"
              :error="modelErrors.temperature"
            >
              <input
                id="identity-temperature"
                v-model.number="modelForm.temperature"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                max="2"
                step="0.1"
                name="temperature"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="savingModel"
              />
            </FormField>

            <FormField
              v-slot="{ describedBy, invalid }"
              label="top_p"
              input-id="identity-top-p"
              :error="modelErrors.top_p"
            >
              <input
                id="identity-top-p"
                v-model.number="modelForm.top_p"
                :class="[ui.input, invalid && ui.inputError]"
                type="number"
                min="0"
                max="1"
                step="0.05"
                name="top_p"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="savingModel"
              />
            </FormField>
          </div>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="请求超时（秒）"
            input-id="identity-timeout"
            :error="modelErrors.request_timeout_seconds"
            hint="超时后任务按失败处理，可在任务页重试"
          >
            <input
              id="identity-timeout"
              v-model.number="modelForm.request_timeout_seconds"
              :class="[ui.input, invalid && ui.inputError]"
              type="number"
              min="1"
              step="1"
              name="request_timeout_seconds"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="savingModel"
            />
          </FormField>

          <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>

          <FormActions
            :dirty="modelDirty"
            :saving="savingModel"
            save-text="保存模型设置"
            @save="onSaveModel"
            @reset="resetModel"
          />
        </form>
      </section>
    </template>
  </div>
</template>