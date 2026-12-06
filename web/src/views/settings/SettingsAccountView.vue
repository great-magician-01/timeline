<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { changePassword } from '../../api/auth'
import { errorMessage, fieldErrors } from '../../api/client'
import { getDMSettings, getFollowSettings, updateDMSettings, updateFollowSettings } from '../../api/users'
import type { DMPolicy } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import AppIcon from '../../components/AppIcon.vue'
import FormActions from '../../components/FormActions.vue'
import FormField from '../../components/FormField.vue'
import { useDirtyTracker, useUnsavedGuard } from '../../composables/useDirtyForm'
import { useToast } from '../../composables/useToast'
import { authState, logout } from '../../stores/auth'
import { ui } from '../../styles/ui'
import { formatDate } from '../../utils/datetime'

const router = useRouter()
const user = computed(() => authState.user)
const suspended = computed(() => authState.user?.status === 'suspended')
const toast = useToast()

const roleLabel = computed(() => {
  const user = authState.user
  if (!user) return ''
  if (user.is_super_admin) return '超级管理员'
  return user.role === 'admin' ? '管理员' : '普通用户'
})

// ---------- 关注审批开关 ----------
const followLoading = ref(true)
const followError = ref('')
const followSaving = ref(false)
const requireApproval = ref(false)

async function loadFollowSettings(): Promise<void> {
  followLoading.value = true
  followError.value = ''
  try {
    const data = await getFollowSettings()
    requireApproval.value = data.require_follow_approval
  } catch (error) {
    followError.value = errorMessage(error)
  } finally {
    followLoading.value = false
  }
}

async function onApprovalChange(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const next = input.checked
  followError.value = ''
  followSaving.value = true
  try {
    const data = await updateFollowSettings(next)
    requireApproval.value = data.require_follow_approval
    input.checked = requireApproval.value
    toast.success('关注审批设置已更新。')
  } catch (error) {
    input.checked = requireApproval.value
    const message = errorMessage(error)
    followError.value = message
    toast.error(message)
  } finally {
    followSaving.value = false
  }
}

// ---------- 私信接收策略 ----------
const dmLoading = ref(true)
const dmError = ref('')
const dmSaving = ref(false)
const dmPolicy = ref<DMPolicy>('all')

const DM_OPTIONS: { value: DMPolicy; label: string; description: string }[] = [
  { value: 'all', label: '所有人', description: '任何登录用户都可以给你发私信（默认）' },
  { value: 'following', label: '仅我关注的人', description: '只有你关注的人可以给你发私信' },
  { value: 'mutual', label: '仅互相关注的人', description: '只有互相关注的用户可以给你发私信' },
  { value: 'none', label: '关闭私信', description: '任何人都不能给你发新的私信，既有会话只读保留' },
]

async function loadDMSettings(): Promise<void> {
  dmLoading.value = true
  dmError.value = ''
  try {
    const data = await getDMSettings()
    dmPolicy.value = data.dm_policy
  } catch (error) {
    dmError.value = errorMessage(error)
  } finally {
    dmLoading.value = false
  }
}

async function onDMChange(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const next = input.value as DMPolicy
  dmError.value = ''
  dmSaving.value = true
  try {
    const data = await updateDMSettings(next)
    dmPolicy.value = data.dm_policy
    toast.success('私信接收设置已更新。')
  } catch (error) {
    // 回滚到保存前的策略：取消本次选中并恢复原选项，避免出现无选中项。
    input.checked = false
    const previous = document.querySelector<HTMLInputElement>(
      'input[name="dm_policy"][value="' + dmPolicy.value + '"]',
    )
    if (previous) previous.checked = true
    const message = errorMessage(error)
    dmError.value = message
    toast.error(message)
  } finally {
    dmSaving.value = false
  }
}

// ---------- 修改密码 ----------
const passwordForm = reactive({ old_password: '', new_password: '' })
const passwordSaving = ref(false)
const passwordError = ref('')
const passwordErrors = ref<Record<string, string>>({})
// 脏状态：密码字段变化即标记未保存；离开页面前确认
const { dirty: passwordDirty, markSaved: markPasswordSaved } = useDirtyTracker([
  () => passwordForm.old_password,
  () => passwordForm.new_password,
])
useUnsavedGuard(() => passwordDirty.value)

function validatePassword(): Record<string, string> {
  const result: Record<string, string> = {}
  if (!passwordForm.old_password) result.old_password = '请输入当前密码'
  if (!passwordForm.new_password) {
    result.new_password = '请输入新密码'
  } else if (passwordForm.new_password.length < 8) {
    result.new_password = '新密码至少需要 8 个字符'
  } else if (passwordForm.new_password === passwordForm.old_password) {
    result.new_password = '新密码不能与当前密码相同'
  }
  return result
}

async function resetPasswordForm(): Promise<void> {
  passwordForm.old_password = ''
  passwordForm.new_password = ''
  passwordErrors.value = {}
  passwordError.value = ''
  await nextTick()
  markPasswordSaved()
}

async function onChangePassword(): Promise<void> {
  passwordError.value = ''
  passwordErrors.value = validatePassword()
  if (Object.keys(passwordErrors.value).length > 0) return

  passwordSaving.value = true
  try {
    await changePassword(passwordForm.old_password, passwordForm.new_password)
    passwordForm.old_password = ''
    passwordForm.new_password = ''
    await nextTick()
    markPasswordSaved()
    toast.success('密码已更新，其他会话已失效。')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      passwordErrors.value = fields
      toast.error('保存失败，请检查表单中的错误')
    } else {
      const message = errorMessage(error)
      passwordError.value = message
      toast.error(message)
    }
  } finally {
    passwordSaving.value = false
  }
}

// ---------- 退出登录 ----------
const loggingOut = ref(false)

async function onLogout(): Promise<void> {
  loggingOut.value = true
  try {
    await logout()
    markPasswordSaved()
    await router.replace({ name: 'home' })
  } finally {
    loggingOut.value = false
  }
}

onMounted(() => {
  void loadFollowSettings()
  void loadDMSettings()
})
</script>

<template>
  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">账号信息</h2>
    <p :class="[ui.pageDesc]">用户名与邮箱由系统管理；邮箱变更尚未开放。</p>

    <AlertNote v-if="suspended" kind="warning">账号已被停用：读操作可用，写操作会被拒绝。</AlertNote>

    <dl :class="[ui.infoList, 'mt-[14px]']">
      <dt :class="[ui.infoTerm]">用户名</dt>
      <dd :class="[ui.infoDetails, ui.mono]">@{{ user?.username }}</dd>
      <dt :class="[ui.infoTerm]">邮箱</dt>
      <dd :class="[ui.infoDetails]">{{ user?.email }}</dd>
      <dt :class="[ui.infoTerm]">角色</dt>
      <dd :class="[ui.infoDetails]">{{ roleLabel }}</dd>
      <dt :class="[ui.infoTerm]">状态</dt>
      <dd :class="[ui.infoDetails]">
        <span v-if="suspended" :class="[ui.badge, ui.badgeDanger]">已停用</span>
        <span v-else :class="[ui.badge]">正常</span>
      </dd>
      <dt :class="[ui.infoTerm]">注册时间</dt>
      <dd :class="[ui.infoDetails]">{{ formatDate(user?.created_at) }}</dd>
    </dl>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">修改密码</h2>
    <p :class="[ui.pageDesc]">修改成功后，其他已登录会话会立即失效，当前会话保留。</p>

    <AlertNote v-if="passwordError" kind="error">{{ passwordError }}</AlertNote>

    <form :class="[ui.form]" novalidate @submit.prevent="onChangePassword">
      <FormField
        v-slot="{ describedBy, invalid }"
        label="当前密码"
        input-id="account-old-password"
        :error="passwordErrors.old_password"
      >
        <input
          id="account-old-password"
          v-model="passwordForm.old_password"
          :class="[ui.input, invalid && ui.inputError]"
          type="password"
          name="old_password"
          autocomplete="current-password"
          placeholder="当前密码"
          :aria-describedby="describedBy"
          :aria-invalid="invalid"
          :disabled="passwordSaving || suspended"
        />
      </FormField>

      <FormField
        v-slot="{ describedBy, invalid }"
        label="新密码"
        input-id="account-new-password"
        :error="passwordErrors.new_password"
        hint="至少 8 个字符"
      >
        <input
          id="account-new-password"
          v-model="passwordForm.new_password"
          :class="[ui.input, invalid && ui.inputError]"
          type="password"
          name="new_password"
          autocomplete="new-password"
          placeholder="新密码"
          :aria-describedby="describedBy"
          :aria-invalid="invalid"
          :disabled="passwordSaving || suspended"
        />
      </FormField>

      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>

      <FormActions
        :dirty="passwordDirty"
        :saving="passwordSaving"
        :disabled="suspended"
        save-text="更新密码"
        @save="onChangePassword"
        @reset="resetPasswordForm"
      />
    </form>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">关注审批</h2>
    <p :class="[ui.pageDesc]">开启后，他人关注你需要你的批准；关闭后关注会直接生效。</p>

    <p v-if="followLoading" :class="[ui.loadingRow]"><span :class="[ui.spinner]" aria-hidden="true"></span> 载入中…</p>

    <template v-else>
      <label :class="[ui.switch]">
        <input
          type="checkbox"
          :class="[ui.switchInput]"
          :checked="requireApproval"
          :disabled="followSaving || suspended"
          @change="onApprovalChange"
        />
        <span>需要我批准新的关注请求</span>
      </label>

      <AlertNote v-if="followError" kind="error" class="mt-3!">{{ followError }}</AlertNote>
    </template>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">私信接收</h2>
    <p :class="[ui.pageDesc]">控制谁可以给你发私信；对方调整策略后，新的发送立即按最新策略校验。</p>

    <p v-if="dmLoading" :class="[ui.loadingRow]"><span :class="[ui.spinner]" aria-hidden="true"></span> 载入中…</p>

    <template v-else>
      <div class="mt-[10px] grid gap-2" role="radiogroup" aria-label="私信接收策略">
        <label
          v-for="option in DM_OPTIONS"
          :key="option.value"
          class="flex items-start gap-2.5 rounded-[10px] border border-solid border-border px-3 py-2"
        >
          <input
            type="radio"
            name="dm_policy"
            :value="option.value"
            :checked="dmPolicy === option.value"
            :disabled="dmSaving || suspended"
            class="mt-1"
            @change="onDMChange"
          />
          <span class="flex flex-col leading-[1.5]">
            <span class="text-[14px] font-semibold">{{ option.label }}</span>
            <span class="text-[12.5px] text-ink-3">{{ option.description }}</span>
          </span>
        </label>
      </div>

      <AlertNote v-if="dmError" kind="error" class="mt-3!">{{ dmError }}</AlertNote>
    </template>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">退出登录</h2>
    <p :class="[ui.pageDesc]">退出后需要重新输入用户名与密码。</p>
    <button :class="[ui.button, ui.buttonSecondary]" type="button" :disabled="loggingOut" @click="onLogout">
      <AppIcon name="logout" :size="17" />
      {{ loggingOut ? '正在退出…' : '退出登录' }}
    </button>
  </section>
</template>