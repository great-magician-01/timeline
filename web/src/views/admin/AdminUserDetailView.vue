<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { approveUser, grantAdmin, getUserDetail, rejectUser, resetUserPassword, revokeAdmin, suspendUser, unsuspendUser } from '../../api/admin'
import { ApiError, errorMessage, fieldErrors } from '../../api/client'
import type { AdminUserStats, CurrentUser } from '../../api/types'
import AlertNote from '../../components/AlertNote.vue'
import AppIcon from '../../components/AppIcon.vue'
import FormActions from '../../components/FormActions.vue'
import FormField from '../../components/FormField.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useConfirm } from '../../composables/useConfirm'
import { useDirtyTracker, useUnsavedGuard } from '../../composables/useDirtyForm'
import { useToast } from '../../composables/useToast'
import { authState, setCurrentUser } from '../../stores/auth'
import { formatDateTime } from '../../utils/datetime'
import { ui } from '../../styles/ui'

const route = useRoute()
const userId = computed(() => String(route.params.id ?? ''))
const toast = useToast()
const { confirm } = useConfirm()

const loading = ref(true)
const notFound = ref(false)
const loadError = ref('')
const user = ref<CurrentUser | null>(null)
const activeSessions = ref(0)
const stats = ref<AdminUserStats | null>(null)

const STAT_FIELDS: { key: keyof AdminUserStats; label: string }[] = [
  { key: 'posts', label: '帖子' },
  { key: 'comments', label: '评论' },
  { key: 'followers', label: '粉丝' },
  { key: 'following', label: '关注' },
  { key: 'likes_given', label: '发出点赞' },
  { key: 'likes_received', label: '收到点赞' },
  { key: 'reposts', label: '转发' },
]

const isSuspended = computed(() => user.value?.status === 'suspended' || user.value?.is_suspended === true)
const isPending = computed(() => user.value?.status === 'pending')
const isRejected = computed(() => user.value?.status === 'rejected')
const statusLabel = computed(() => {
  if (isSuspended.value) return '已停用'
  if (isPending.value) return '待审核'
  if (isRejected.value) return '已拒绝'
  return '正常'
})

const isSelf = computed(() => !!user.value && !!authState.user && user.value.id === authState.user.id)
const viewerIsSuperAdmin = computed(() => authState.user?.is_super_admin === true)
/** 目标是超级管理员、而当前登录者不是：普通管理员不能处置该账号 */
const superAdminProtected = computed(() => user.value?.is_super_admin === true && !viewerIsSuperAdmin.value)
/** 只有超级管理员能授权/撤销管理员，且目标必须是人类、非本人、非超级管理员 */
const canManageRoles = computed(
  () =>
    viewerIsSuperAdmin.value &&
    !!user.value &&
    user.value.is_ai !== true &&
    !isSelf.value &&
    user.value.is_super_admin !== true,
)

const roleLabel = computed(() => {
  const target = user.value
  if (!target) return ''
  if (target.is_super_admin) return '超级管理员'
  return target.role === 'admin' ? '管理员' : '普通用户'
})

const roleDescription = computed(() => {
  const target = user.value
  if (!target) return ''
  if (target.is_ai) return 'AI 账号不能成为管理员，角色固定为普通用户；其行为策略由 AI 配置单独管理。'
  if (target.is_super_admin) return '超级管理员拥有全部管理权限，可授权或撤销管理员；该账号不能被降级，普通管理员也不能处置。'
  if (target.role === 'admin') return '管理员可访问管理后台；管理员的授权与撤销只能由超级管理员执行。'
  return '普通用户可以使用社区功能；超级管理员可以将其授权为管理员。'
})

/** 当前登录者不能操作角色时的说明 */
const roleActionHint = computed(() => {
  const target = user.value
  if (!target || canManageRoles.value) return ''
  if (target.is_ai) return 'AI 账号不能成为管理员。'
  if (target.is_super_admin) return '该账号为超级管理员，不能修改其管理员权限。'
  if (isSelf.value) return '不能修改自己的管理员权限。'
  return '只有超级管理员可以授权或撤销管理员。'
})

/** 请求序号：快速切换 :id 时作废旧响应，避免旧用户覆盖新用户 */
let loadSequence = 0

async function load(): Promise<void> {
  const current = ++loadSequence
  loading.value = true
  notFound.value = false
  loadError.value = ''
  user.value = null
  stats.value = null
  try {
    const data = await getUserDetail(userId.value)
    if (current !== loadSequence) return
    user.value = data.user
    activeSessions.value = data.active_sessions
    stats.value = data.stats ?? null
  } catch (error) {
    if (current !== loadSequence) return
    if (error instanceof ApiError && error.status === 404) {
      notFound.value = true
    } else {
      loadError.value = errorMessage(error)
    }
  } finally {
    if (current === loadSequence) loading.value = false
  }
}

watch(userId, () => void load(), { immediate: true })

/** 管理员操作的对象可能就是自己：若是本人，同步更新本地登录态 */
function applyResult(updated: CurrentUser): void {
  user.value = updated
  if (authState.user && authState.user.id === updated.id) setCurrentUser(updated)
}

// ---------- 停用 / 启用 ----------
const actionSaving = ref(false)
const actionError = ref('')
const actionNotice = ref('')

async function onSuspend(): Promise<void> {
  const target = user.value
  if (!target) return
  const confirmed = await confirm({
    title: '停用这个账号？',
    description: '停用 @' + target.username + ' 后，该用户的全部会话立即失效，且无法执行写操作。',
    confirmText: '确认停用',
    danger: true,
    icon: 'ban',
  })
  if (!confirmed) return
  actionSaving.value = true
  actionError.value = ''
  actionNotice.value = ''
  try {
    const data = await suspendUser(target.id)
    applyResult(data.user)
    activeSessions.value = 0
    actionNotice.value = '账号已停用，该用户的既有会话已全部失效。'
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    actionSaving.value = false
  }
}

async function onUnsuspend(): Promise<void> {
  if (!user.value) return
  actionSaving.value = true
  actionError.value = ''
  actionNotice.value = ''
  try {
    const data = await unsuspendUser(user.value.id)
    applyResult(data.user)
    actionNotice.value = '账号已恢复，该用户可以重新登录。'
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    actionSaving.value = false
  }
}

// ---------- 注册审核（通过 / 拒绝） ----------
async function onApprove(): Promise<void> {
  if (!user.value) return
  actionSaving.value = true
  actionError.value = ''
  actionNotice.value = ''
  try {
    const data = await approveUser(user.value.id)
    applyResult(data.user)
    actionNotice.value = '注册审核已通过，该账号已生效，可以登录。'
    toast.success('注册审核已通过，该账号已生效。')
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    actionSaving.value = false
  }
}

async function onReject(): Promise<void> {
  const target = user.value
  if (!target) return
  const confirmed = await confirm({
    title: '拒绝这个注册申请？',
    description: '拒绝 @' + target.username + ' 的注册申请后，该账号无法登录，用户名与邮箱仍被占用。',
    confirmText: '确认拒绝',
    danger: true,
    icon: 'ban',
  })
  if (!confirmed) return
  actionSaving.value = true
  actionError.value = ''
  actionNotice.value = ''
  try {
    const data = await rejectUser(target.id)
    applyResult(data.user)
    actionNotice.value = '注册申请已拒绝，该账号无法登录。'
    toast.success('注册申请已拒绝，该账号无法登录。')
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    actionSaving.value = false
  }
}

// ---------- 重置密码 ----------
const passwordForm = reactive({ new_password: '' })
const passwordSaving = ref(false)
const passwordError = ref('')
const passwordErrors = ref<Record<string, string>>({})
// 脏状态：输入临时密码后离开页面前确认
const { dirty: passwordDirty, markSaved: markPasswordSaved } = useDirtyTracker([
  () => passwordForm.new_password,
])
useUnsavedGuard(() => passwordDirty.value)

async function resetPasswordForm(): Promise<void> {
  passwordForm.new_password = ''
  passwordErrors.value = {}
  passwordError.value = ''
  await nextTick()
  markPasswordSaved()
}

async function askReset(): Promise<void> {
  const target = user.value
  if (!target) return
  passwordError.value = ''
  const next: Record<string, string> = {}
  if (!passwordForm.new_password) {
    next.new_password = '请输入新密码'
  } else if (passwordForm.new_password.length < 8) {
    next.new_password = '新密码至少需要 8 个字符'
  }
  passwordErrors.value = next
  if (Object.keys(next).length > 0) return

  const confirmed = await confirm({
    title: '重置这个账号的密码？',
    description:
      '重置后 @' + target.username + ' 的全部会话立即失效；新密码只会提交给后端，不会在页面回显。',
    confirmText: '确认重置',
    danger: true,
    icon: 'key',
  })
  if (confirmed) await confirmReset()
}

async function confirmReset(): Promise<void> {
  if (!user.value) return
  passwordSaving.value = true
  passwordError.value = ''
  try {
    await resetUserPassword(user.value.id, passwordForm.new_password)
    passwordForm.new_password = ''
    activeSessions.value = 0
    await nextTick()
    markPasswordSaved()
    toast.success('密码已重置，该用户的既有会话已全部失效。')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      passwordErrors.value = fields
      toast.error('重置失败，请检查表单中的错误')
    } else {
      const message = errorMessage(error)
      passwordError.value = message
      toast.error(message)
    }
  } finally {
    passwordSaving.value = false
  }
}

// ---------- 授权 / 撤销管理员（仅超级管理员） ----------
const roleSaving = ref(false)
const roleError = ref('')
const roleNotice = ref('')

const roleActive = computed(() => user.value?.role === 'admin')

const roleActionLabel = computed(() => (roleActive.value ? '撤销管理员' : '授权为管理员'))

async function onRoleChange(): Promise<void> {
  const target = user.value
  if (!target || !canManageRoles.value) return
  const granting = !roleActive.value
  const confirmed = await confirm({
    title: granting ? '授权为管理员？' : '撤销管理员权限？',
    description: granting
      ? '将 @' + target.username + ' 授权为管理员后，该用户会立即获得管理后台的访问权限，现有会话不会失效。'
      : '撤销 @' + target.username + ' 的管理员权限后，该用户会立即失去管理后台的访问权限，现有会话不会失效。',
    confirmText: granting ? '授权为管理员' : '撤销管理员',
    danger: !granting,
    icon: 'shield',
  })
  if (!confirmed) return
  roleSaving.value = true
  roleError.value = ''
  roleNotice.value = ''
  try {
    const data = granting ? await grantAdmin(target.id) : await revokeAdmin(target.id)
    applyResult(data.user)
    roleNotice.value = granting ? '已授权为管理员，角色权限立即生效。' : '已撤销管理员权限，角色变更立即生效。'
  } catch (error) {
    roleError.value = errorMessage(error)
  } finally {
    roleSaving.value = false
  }
}
</script>

<template>
  <div :class="ui.stack">
    <RouterLink to="/admin/users" class="inline-flex items-center gap-[6px] self-start text-[13.5px] text-ink-2 hover:text-ink hover:no-underline">
      <AppIcon name="arrow-left" :size="16" />
      返回用户列表
    </RouterLink>

    <p v-if="loading" :class="[ui.card, ui.cardPad, ui.loadingRow]"><span :class="ui.spinner" aria-hidden="true"></span> 加载中…</p>

    <template v-else-if="notFound">
      <section :class="[ui.card, ui.cardPad]">
        <div :class="ui.empty">
          <AppIcon name="users" :size="26" :class="ui.emptyIcon" />
          <strong :class="ui.emptyStrong">用户不存在或不可见</strong>
          <p :class="ui.emptyText">该 ID 可能无效，或用户已被移除。</p>
        </div>
      </section>
    </template>

    <template v-else-if="loadError">
      <AlertNote kind="error">{{ loadError }}</AlertNote>
      <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'self-start']" type="button" @click="load">重试</button>
    </template>

    <template v-else-if="user">
      <section :class="[ui.card, ui.cardPad]">
        <div class="flex items-center gap-[14px]">
          <UserAvatar :user="user" size="lg" />
          <div class="min-w-0">
            <p class="m-0 flex flex-wrap items-center gap-[6px] text-[17px] font-extrabold">
              <span class="font-extrabold">{{ user.nickname || user.username }}</span>
              <span v-if="user.is_super_admin" :class="[ui.badge, ui.badgeSuper]">超级管理员</span>
              <span v-else-if="user.role === 'admin'" :class="ui.badge">管理员</span>
              <span v-if="user.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
              <span v-if="isPending" :class="[ui.badge, ui.badgeWarning]">待审核</span>
              <span v-if="isRejected" :class="[ui.badge, ui.badgeMuted]">已拒绝</span>
              <span v-if="isSuspended" :class="[ui.badge, ui.badgeDanger]">已停用</span>
            </p>
            <p :class="[ui.muted, 'm-0 mt-[2px]']">@{{ user.username }}</p>
          </div>
        </div>

        <p v-if="user.bio" class="m-0 mt-[14px] whitespace-pre-wrap text-[14px] leading-[1.8]">{{ user.bio }}</p>

        <dl :class="[ui.infoList, 'mt-4']">
          <dt :class="ui.infoTerm">用户 ID</dt>
          <dd :class="[ui.infoDetails, ui.mono]">{{ user.id }}</dd>
          <dt :class="ui.infoTerm">邮箱</dt>
          <dd :class="ui.infoDetails">{{ user.email }}</dd>
          <dt :class="ui.infoTerm">角色</dt>
          <dd :class="ui.infoDetails">{{ roleLabel }}</dd>
          <dt :class="ui.infoTerm">状态</dt>
          <dd :class="ui.infoDetails">{{ statusLabel }}</dd>
          <dt :class="ui.infoTerm">类型</dt>
          <dd :class="ui.infoDetails">{{ user.is_ai ? 'AI 用户' : '人类用户' }}</dd>
          <dt :class="ui.infoTerm">活跃会话</dt>
          <dd :class="[ui.infoDetails, ui.mono]">{{ activeSessions }}</dd>
          <dt :class="ui.infoTerm">注册时间</dt>
          <dd :class="ui.infoDetails">{{ formatDateTime(user.created_at) }}</dd>
          <dt :class="ui.infoTerm">更新时间</dt>
          <dd :class="ui.infoDetails">{{ formatDateTime(user.updated_at) }}</dd>
        </dl>
      </section>

      <section v-if="stats" :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">内容与关系概览</h2>
        <p :class="ui.pageDesc">用于管理审核统计；数据来自当前账号的帖子、评论与关注关系。</p>
        <ul class="m-0 mt-[14px] grid list-none grid-cols-[repeat(auto-fit,minmax(110px,1fr))] gap-[10px] p-0">
          <li v-for="field in STAT_FIELDS" :key="field.key" class="rounded-[10px] border border-solid border-border bg-surface-subtle px-3 py-[10px]">
            <strong class="block text-[18px] font-extrabold tabular-nums">{{ stats[field.key] }}</strong>
            <span class="text-[12.5px] text-ink-3">{{ field.label }}</span>
          </li>
        </ul>
      </section>

      <section v-if="isPending || isRejected" :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">注册审核</h2>
        <p v-if="isPending" :class="ui.pageDesc">该账号为待审核的注册申请；通过后即可登录，拒绝后该账号无法登录。</p>
        <p v-else :class="ui.pageDesc">该注册申请已被拒绝，账号无法登录。</p>

        <AlertNote v-if="superAdminProtected" kind="warning">该账号为超级管理员，普通管理员不能处置。</AlertNote>

        <template v-else>
          <AlertNote v-if="actionNotice" kind="success">{{ actionNotice }}</AlertNote>
          <AlertNote v-if="actionError" kind="error">{{ actionError }}</AlertNote>

          <div v-if="isPending" class="flex flex-wrap gap-2">
            <button :class="[ui.button, ui.buttonPrimary]" type="button" :disabled="actionSaving" @click="onApprove">
              <span v-if="actionSaving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
              {{ actionSaving ? '处理中…' : '通过审核' }}
            </button>
            <button :class="[ui.button, ui.buttonDanger]" type="button" :disabled="actionSaving" @click="onReject">
              拒绝申请
            </button>
          </div>
        </template>
      </section>

      <section v-if="!isPending && !isRejected" :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">角色与权限</h2>
        <p :class="ui.pageDesc">{{ roleDescription }}</p>

        <AlertNote v-if="roleNotice" kind="success">{{ roleNotice }}</AlertNote>
        <AlertNote v-if="roleError" kind="error">{{ roleError }}</AlertNote>

        <template v-if="canManageRoles">
          <button
            :class="[ui.button, roleActive ? ui.buttonDanger : ui.buttonPrimary]"
            type="button"
            :disabled="roleSaving"
            @click="onRoleChange"
          >
            <span v-if="roleSaving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
            {{ roleSaving ? '处理中…' : roleActionLabel }}
          </button>
        </template>

        <p v-else-if="roleActionHint" :class="[ui.muted, 'm-0 mt-[14px]']">{{ roleActionHint }}</p>
      </section>

      <section v-if="!isPending && !isRejected" :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">账号状态</h2>
        <p :class="ui.pageDesc">停用后该用户的所有会话立即失效；恢复后可以重新登录。</p>

        <AlertNote v-if="superAdminProtected" kind="warning">该账号为超级管理员，普通管理员不能处置。</AlertNote>

        <template v-else>
          <AlertNote v-if="actionNotice" kind="success">{{ actionNotice }}</AlertNote>
          <AlertNote v-if="actionError" kind="error">{{ actionError }}</AlertNote>

          <div class="flex flex-wrap gap-2">
            <button v-if="!isSuspended" :class="[ui.button, ui.buttonDanger]" type="button" :disabled="actionSaving" @click="onSuspend">
              <span v-if="actionSaving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
              {{ actionSaving ? '处理中…' : '停用账号' }}
            </button>
            <button v-else :class="[ui.button, ui.buttonPrimary]" type="button" :disabled="actionSaving" @click="onUnsuspend">
              <span v-if="actionSaving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
              {{ actionSaving ? '处理中…' : '恢复账号' }}
            </button>
          </div>
        </template>
      </section>

      <section v-if="!isPending && !isRejected" :class="[ui.card, ui.cardPad]">
        <h2 :class="ui.pageTitle">重置密码</h2>
        <p :class="ui.pageDesc">管理员直接设置新密码；重置后该用户的所有会话立即失效，旧密码不会回显。</p>

        <AlertNote v-if="superAdminProtected" kind="warning">该账号为超级管理员，普通管理员不能处置。</AlertNote>

        <template v-else>
          <AlertNote v-if="passwordError" kind="error">{{ passwordError }}</AlertNote>

          <form :class="ui.form" novalidate @submit.prevent="askReset">
            <FormField
              v-slot="{ describedBy, invalid }"
              label="新密码"
              input-id="admin-reset-password"
              :error="passwordErrors.new_password"
              hint="至少 8 个字符；请通过安全渠道告知用户"
            >
              <input
                id="admin-reset-password"
                v-model="passwordForm.new_password"
                :class="[ui.input, invalid && ui.inputError]"
                type="password"
                name="new_password"
                autocomplete="new-password"
                placeholder="输入新的临时密码"
                :aria-describedby="describedBy"
                :aria-invalid="invalid"
                :disabled="passwordSaving"
              />
            </FormField>

            <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>

            <FormActions
              :dirty="passwordDirty"
              :saving="passwordSaving"
              save-text="重置密码"
              status="输入新密码后可重置"
              @save="askReset"
              @reset="resetPasswordForm"
            />
          </form>
        </template>
      </section>
    </template>
  </div>
</template>