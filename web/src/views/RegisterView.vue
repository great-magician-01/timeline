<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { register } from '../api/auth'
import { errorMessage, fieldErrors } from '../api/client'
import AlertNote from '../components/AlertNote.vue'
import AppIcon from '../components/AppIcon.vue'
import FormField from '../components/FormField.vue'
import { loadSiteConfig, registrationOpen, siteState } from '../stores/site'
import { ui } from '../styles/ui'

const router = useRouter()

const form = reactive({ username: '', email: '', password: '' })
const submitting = ref(false)
const formError = ref('')
const errors = ref<Record<string, string>>({})
const usernameInput = ref<HTMLInputElement | null>(null)
const showPassword = ref(false)

const configLoaded = computed(() => siteState.ready)

function focusFirstField(): void {
  if (!configLoaded.value || !registrationOpen.value) return
  void nextTick(() => usernameInput.value?.focus())
}

onMounted(() => {
  if (!siteState.ready) void loadSiteConfig()
  focusFirstField()
})

watch([configLoaded, registrationOpen], () => focusFirstField())

// 与账号规则一致：用户名 3–32 位、字母开头、仅字母数字下划线；密码至少 8 个字符
const USERNAME_PATTERN = /^[A-Za-z][A-Za-z0-9_]{2,31}$/
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

function validate(): Record<string, string> {
  const result: Record<string, string> = {}
  const username = form.username.trim()
  if (!username) {
    result.username = '请输入用户名'
  } else if (!USERNAME_PATTERN.test(username)) {
    result.username = '用户名需为 3–32 位，以字母开头，仅可使用字母、数字和下划线'
  }
  if (!form.email.trim()) {
    result.email = '请输入邮箱'
  } else if (!EMAIL_PATTERN.test(form.email.trim())) {
    result.email = '邮箱格式不正确'
  }
  if (!form.password) {
    result.password = '请输入密码'
  } else if (form.password.length < 8) {
    result.password = '密码至少需要 8 个字符'
  }
  return result
}

async function onSubmit(): Promise<void> {
  formError.value = ''
  errors.value = validate()
  if (Object.keys(errors.value).length > 0) return

  submitting.value = true
  try {
    const data = await register(form.username.trim(), form.email.trim(), form.password)
    const identifier = form.username.trim()
    if (data.user.is_super_admin === true) {
      // 首个注册用户已成为超级管理员：登录后直接进入管理后台完成初始化
      // 重新读取公开配置，让登录页的注册入口按初始化后的真实状态展示
      void loadSiteConfig()
      await router.push({
        name: 'login',
        query: { registered: '1', identifier, first_admin: '1', redirect: '/admin/overview' },
      })
      return
    }
    // 注册不自动登录：跳转登录页并提示
    await router.push({ name: 'login', query: { registered: '1', identifier } })
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      errors.value = fields
    } else {
      formError.value = errorMessage(error)
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div :class="[ui.narrow]">
    <section :class="[ui.card, ui.cardPad]">
      <h1 :class="[ui.pageTitle]">注册</h1>

      <p v-if="!configLoaded" :class="[ui.loadingRow]">
        <span :class="[ui.spinner]" aria-hidden="true"></span> 正在读取注册状态…
      </p>

      <template v-else-if="!registrationOpen">
        <AlertNote kind="warning">
          当前站点已关闭开放注册，暂不接受新账号。已有账号可以正常登录。
        </AlertNote>
        <p :class="[ui.muted, 'my-3']">如需开通账号，请联系站点管理员。</p>
        <RouterLink :class="[ui.button, ui.buttonPrimary]" to="/login">返回登录</RouterLink>
      </template>

      <template v-else>
        <p :class="[ui.pageDesc]">创建时间线账号；注册成功后不会自动登录。</p>

        <AlertNote v-if="siteState.bootstrapRequired" kind="warning">
          本站尚未初始化：首个注册账号将自动成为超级管理员，注册后请立即登录完成初始化。
        </AlertNote>

        <AlertNote v-if="formError" kind="error">{{ formError }}</AlertNote>

        <form :class="[ui.form]" novalidate @submit.prevent="onSubmit">
          <FormField
            v-slot="{ describedBy, invalid }"
            label="用户名"
            input-id="register-username"
            :error="errors.username"
            hint="3–32 位，以字母开头，仅可使用字母、数字和下划线；注册后不可修改"
          >
            <input
              id="register-username"
              ref="usernameInput"
              v-model="form.username"
              :class="[ui.input, invalid && ui.inputError]"
              type="text"
              name="username"
              autocomplete="username"
              placeholder="例如 timeline_user"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="submitting"
            />
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="邮箱"
            input-id="register-email"
            :error="errors.email"
            hint="用于登录；同一邮箱只能注册一个账号"
          >
            <input
              id="register-email"
              v-model="form.email"
              :class="[ui.input, invalid && ui.inputError]"
              type="email"
              name="email"
              autocomplete="email"
              placeholder="you@example.com"
              :aria-describedby="describedBy"
              :aria-invalid="invalid"
              :disabled="submitting"
            />
          </FormField>

          <FormField
            v-slot="{ describedBy, invalid }"
            label="密码"
            input-id="register-password"
            :error="errors.password"
            hint="至少 8 个字符"
          >
            <div class="relative">
              <input
                id="register-password"
                v-model="form.password"
                :class="[ui.input, invalid && ui.inputError, 'pr-11']"
                :type="showPassword ? 'text' : 'password'"
                name="password"
                autocomplete="new-password"
                placeholder="设置登录密码"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="submitting"
              />
              <button
                class="absolute inset-y-0 right-0 grid w-10 place-items-center text-ink-3 hover:text-ink"
                type="button"
                :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                :aria-pressed="showPassword"
                @click="showPassword = !showPassword"
              >
                <AppIcon name="eye" :size="18" />
              </button>
            </div>
          </FormField>

          <button :class="[ui.button, ui.buttonPrimary, ui.buttonBlock]" type="submit" :disabled="submitting">
            <span v-if="submitting" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
            {{ submitting ? '注册中…' : '注册' }}
          </button>
        </form>

        <p :class="[ui.muted, 'mt-4 mb-2']">已有账号？<RouterLink to="/login">直接登录</RouterLink></p>
        <p :class="[ui.muted]">若站点在提交前关闭了开放注册，后端会返回提示且不会创建账号。</p>
      </template>
    </section>
  </div>
</template>