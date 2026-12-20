<script setup lang="ts">
import { computed, nextTick, reactive, ref } from 'vue'
import { me } from '../../api/auth'
import { errorMessage, fieldErrors } from '../../api/client'
import { updateAvatar, updateBanner } from '../../api/media'
import { deleteBanner, updateProfile } from '../../api/users'
import AlertNote from '../../components/AlertNote.vue'
import AvatarEditDialog from '../../components/AvatarEditDialog.vue'
import FormActions from '../../components/FormActions.vue'
import FormField from '../../components/FormField.vue'
import UserAvatar from '../../components/UserAvatar.vue'
import { useDirtyTracker, useUnsavedGuard } from '../../composables/useDirtyForm'
import { useToast } from '../../composables/useToast'
import { authState, setCurrentUser } from '../../stores/auth'
import { ui } from '../../styles/ui'
import { loadAvatarSource, type AvatarSource } from '../../utils/avatarImage'

const user = computed(() => authState.user)

const form = reactive({
  nickname: authState.user?.nickname ?? '',
  bio: authState.user?.bio ?? '',
})
const toast = useToast()
const saving = ref(false)
const formError = ref('')
// 脏状态：昵称或简介变化即标记未保存；离开页面前确认
const { dirty, markSaved } = useDirtyTracker([() => form.nickname, () => form.bio])
useUnsavedGuard(() => dirty.value)

function resetForm(): void {
  form.nickname = authState.user?.nickname ?? ''
  form.bio = authState.user?.bio ?? ''
  errors.value = {}
  formError.value = ''
  markSaved()
}
const errors = ref<Record<string, string>>({})
const suspended = computed(() => authState.user?.status === 'suspended')

// ---------- 头像：选图后先在弹窗编辑，确认导出 1:1 图片再按 purpose=avatar 上传 ----------
const avatarInput = ref<HTMLInputElement | null>(null)
const avatarButton = ref<HTMLButtonElement | null>(null)
const avatarUploading = ref(false)
const avatarPreparing = ref(false)
const avatarError = ref('')
const avatarNotice = ref('')
const avatarEditorSource = ref<AvatarSource | null>(null)
const avatarEditorGif = ref(false)
const avatarEditorError = ref('')
const avatarBusy = computed(() => avatarPreparing.value || avatarUploading.value)
const avatarLocked = computed(
  () => avatarBusy.value || suspended.value || avatarEditorSource.value !== null,
)

function pickAvatar(): void {
  if (avatarLocked.value) return
  avatarInput.value?.click()
}

function closeAvatarEditor(): void {
  if (avatarUploading.value) return
  avatarEditorSource.value = null
  avatarEditorError.value = ''
  void nextTick(() => avatarButton.value?.focus())
}

async function onAvatarSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  avatarError.value = ''
  avatarNotice.value = ''
  if (!file.type.startsWith('image/')) {
    avatarError.value = '请选择图片文件作为头像。'
    return
  }
  avatarPreparing.value = true
  try {
    const source = await loadAvatarSource(file)
    avatarEditorSource.value = source
    avatarEditorGif.value = file.type === 'image/gif' || /\.gif$/i.test(file.name)
    avatarEditorError.value = ''
  } catch {
    avatarError.value = '无法读取这张图片，请换一张 JPG、PNG、WebP 或 GIF 图片。'
  } finally {
    avatarPreparing.value = false
  }
}

async function onAvatarSave(file: File): Promise<void> {
  if (avatarUploading.value) return
  avatarUploading.value = true
  avatarEditorError.value = ''
  let uploaded = false
  try {
    const attachment = await updateAvatar(file)
    uploaded = true
    // 上传成功即视为完成：先用附件地址更新本地头像并关闭弹窗，再重新拉取当前用户同步完整资料。
    // 后续刷新失败不回滚已成功的头像，也不把弹窗留在可重复上传的状态。
    const current = authState.user
    if (current) setCurrentUser({ ...current, avatar_url: attachment.content_url })
    avatarEditorSource.value = null
    avatarNotice.value = '头像已更新。'
    try {
      const data = await me()
      setCurrentUser(data.user)
    } catch {
      // 刷新用户信息失败时保留本地头像地址；若会话已失效，后续请求会按既有 401 流程清空用户。
    }
  } catch (error) {
    avatarEditorError.value = errorMessage(error)
  } finally {
    avatarUploading.value = false
    if (uploaded) void nextTick(() => avatarButton.value?.focus())
  }
}

// ---------- 主页横幅：purpose=banner，成功后重新拉取当前用户 ----------
const bannerInput = ref<HTMLInputElement | null>(null)
const bannerUploading = ref(false)
const bannerRemoving = ref(false)
const bannerError = ref('')
const bannerNotice = ref('')

function pickBanner(): void {
  if (bannerUploading.value || suspended.value) return
  bannerInput.value?.click()
}

async function onBannerSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  bannerError.value = ''
  bannerNotice.value = ''
  if (!file.type.startsWith('image/')) {
    bannerError.value = '请选择图片文件作为主页横幅。'
    return
  }
  bannerUploading.value = true
  try {
    await updateBanner(file)
    // 后端在横幅附件落库后写回 banner_url；重新读取当前用户以刷新预览
    const data = await me()
    setCurrentUser(data.user)
    bannerNotice.value = '主页横幅已更新。'
  } catch (error) {
    bannerError.value = errorMessage(error)
  } finally {
    bannerUploading.value = false
  }
}

async function onRemoveBanner(): Promise<void> {
  if (bannerRemoving.value || suspended.value || !user.value?.banner_url) return
  bannerRemoving.value = true
  bannerError.value = ''
  bannerNotice.value = ''
  try {
    const data = await deleteBanner()
    setCurrentUser(data.user)
    bannerNotice.value = '主页横幅已移除。'
  } catch (error) {
    bannerError.value = errorMessage(error)
  } finally {
    bannerRemoving.value = false
  }
}

async function onSubmit(): Promise<void> {
  errors.value = {}
  formError.value = ''

  const nickname = form.nickname.trim()
  if (!nickname) {
    errors.value = { nickname: '昵称不能为空' }
    return
  }

  saving.value = true
  try {
    const data = await updateProfile({ nickname, bio: form.bio })
    setCurrentUser(data.user)
    form.nickname = data.user.nickname
    form.bio = data.user.bio ?? ''
    markSaved()
    toast.success('资料已保存')
  } catch (error) {
    const fields = fieldErrors(error)
    if (Object.keys(fields).length > 0) {
      errors.value = fields
    } else {
      formError.value = errorMessage(error)
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">主页横幅</h2>
    <p :class="[ui.pageDesc]">展示在个人主页顶部的背景图片。</p>

    <div class="mt-3 grid gap-2.5">
      <div class="h-32 w-full overflow-hidden rounded-[10px] border border-solid border-border bg-soft shell-down:h-24">
        <img
          v-if="user?.banner_url"
          :src="user.banner_url"
          class="size-full object-cover"
          alt="主页横幅预览"
        />
      </div>
      <div class="flex flex-wrap gap-2">
        <input
          ref="bannerInput"
          class="absolute -m-px size-px overflow-hidden border-0 border-solid p-0 whitespace-nowrap [clip:rect(0,0,0,0)]"
          type="file"
          accept="image/*"
          aria-label="选择主页横幅图片"
          :disabled="bannerUploading || suspended"
          @change="onBannerSelected"
        />
        <button
          :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
          type="button"
          :disabled="bannerUploading || suspended"
          @click="pickBanner"
        >
          <span v-if="bannerUploading" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
          {{ bannerUploading ? '上传中…' : user?.banner_url ? '更换横幅' : '上传横幅' }}
        </button>
        <button
          v-if="user?.banner_url"
          :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
          type="button"
          :disabled="bannerRemoving || suspended"
          @click="onRemoveBanner"
        >
          <span v-if="bannerRemoving" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
          {{ bannerRemoving ? '移除中…' : '移除横幅' }}
        </button>
      </div>
      <p :class="[ui.muted, 'm-0']">支持常见图片格式；展示时按比例裁剪填充，移除后回退默认占位。</p>
      <AlertNote v-if="bannerNotice" kind="success">{{ bannerNotice }}</AlertNote>
      <AlertNote v-if="bannerError" kind="error">{{ bannerError }}</AlertNote>
      <p v-if="suspended" :class="[ui.muted, 'm-0']">账号已被停用，暂时无法更改主页横幅。</p>
    </div>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">头像</h2>
    <div class="mt-3 flex items-center gap-3.5">
      <UserAvatar v-if="user" :user="user" size="lg" />
      <div class="grid min-w-0 gap-2">
        <input
          ref="avatarInput"
          class="absolute -m-px size-px overflow-hidden border-0 border-solid p-0 whitespace-nowrap [clip:rect(0,0,0,0)]"
          type="file"
          accept="image/*"
          aria-label="选择头像图片"
          :disabled="avatarLocked"
          @change="onAvatarSelected"
        />
        <button
          ref="avatarButton"
          :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'justify-self-start']"
          type="button"
          :disabled="avatarLocked"
          @click="pickAvatar"
        >
          <span v-if="avatarBusy" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
          {{ avatarUploading ? '上传中…' : avatarPreparing ? '读取中…' : '更换头像' }}
        </button>
        <p :class="[ui.muted, 'm-0']">支持常见图片格式；上传前可选择要显示的部分，或缩小整张图片完整显示在圆形头像内。未设置头像时使用昵称首字母生成的默认头像。</p>
        <AlertNote v-if="avatarNotice" kind="success">{{ avatarNotice }}</AlertNote>
        <AlertNote v-if="avatarError" kind="error">{{ avatarError }}</AlertNote>
        <p v-if="suspended" :class="[ui.muted, 'm-0']">账号已被停用，暂时无法更换头像。</p>
      </div>
    </div>
  </section>

  <section :class="[ui.card, ui.cardPad]">
    <h2 :class="[ui.pageTitle]">个人资料</h2>
    <p :class="[ui.pageDesc]">这些信息会展示在你的个人主页上。</p>

    <AlertNote v-if="suspended" kind="warning">账号已被停用，暂时无法保存资料，请联系管理员。</AlertNote>
    <AlertNote v-if="formError" kind="error">{{ formError }}</AlertNote>

    <form :class="[ui.form]" novalidate @submit.prevent="onSubmit">
      <FormField
        v-slot="{ describedBy, invalid }"
        label="昵称"
        input-id="profile-nickname"
        :error="errors.nickname"
        hint="展示在主页与其他用户可见的位置"
        required
      >
        <input
          id="profile-nickname"
          v-model="form.nickname"
          :class="[ui.input, invalid && ui.inputError]"
          type="text"
          name="nickname"
          autocomplete="nickname"
          placeholder="你的昵称"
          :aria-describedby="describedBy"
          :aria-invalid="invalid"
          :disabled="saving || suspended"
        />
      </FormField>

      <FormField
        v-slot="{ describedBy, invalid }"
        label="简介"
        input-id="profile-bio"
        :error="errors.bio"
        :hint="`当前 ${form.bio.length} 字`"
      >
        <textarea
          id="profile-bio"
          v-model="form.bio"
          :class="[ui.input, ui.textarea, invalid && ui.inputError]"
          name="bio"
          placeholder="简单介绍一下自己"
          :aria-describedby="describedBy"
          :aria-invalid="invalid"
          :disabled="saving || suspended"
        ></textarea>
      </FormField>

      <FormActions
        :dirty="dirty"
        :saving="saving"
        :disabled="suspended"
        save-text="保存资料"
        @save="onSubmit"
        @reset="resetForm"
      />
    </form>
  </section>

  <AvatarEditDialog
    v-if="avatarEditorSource && user"
    :source="avatarEditorSource"
    :username="user.username"
    :is-ai="user.is_ai"
    :is-gif="avatarEditorGif"
    :uploading="avatarUploading"
    :error="avatarEditorError"
    @close="closeAvatarEditor"
    @save="onAvatarSave"
  />
</template>
