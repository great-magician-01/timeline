<script setup lang="ts">
// 全站时间线（docs/PAGES_AND_PERMISSIONS.md P-03）：
// 游客欢迎区、登录用户的快速发布、全部/人类/AI 筛选、待处理关注申请提示与游标分页列表。
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { errorMessage } from '../api/client'
import { createPost, fetchTimeline } from '../api/posts'
import type { TimelineFilter } from '../api/posts'
import { listFollowRequests } from '../api/social'
import type { Attachment, DriveFile, PostBrief, Visibility } from '../api/types'
import AlertNote from '../components/AlertNote.vue'
import AppIcon from '../components/AppIcon.vue'
import DrivePicker from '../components/DrivePicker.vue'
import EmojiPicker from '../components/EmojiPicker.vue'
import MediaUploader from '../components/MediaUploader.vue'
import MoreMenu from '../components/MoreMenu.vue'
import PostCard from '../components/PostCard.vue'
import PostFeed from '../components/PostFeed.vue'
import UserAvatar from '../components/UserAvatar.vue'
import { useCursorList } from '../composables/useCursorList'
import { useToast } from '../composables/useToast'
import { authState } from '../stores/auth'
import { registrationOpen } from '../stores/site'
import { ui } from '../styles/ui'
import { insertAtSelection } from '../utils/emoji'
import { textToParagraphHTML } from '../utils/text'
import { extractPastedImages } from '../utils/clipboard'

const route = useRoute()
const router = useRouter()
const toast = useToast()
const user = computed(() => authState.user)

const FILTERS: { value: TimelineFilter; label: string }[] = [
  { value: 'all', label: '全部' },
  { value: 'human', label: '人类' },
  { value: 'ai', label: 'AI' },
]
const FILTER_VALUES: string[] = ['all', 'human', 'ai']

/** 筛选条件同步到地址栏（?filter=human|ai），刷新与回退都能保留 */
function filterFromQuery(): TimelineFilter {
  const value = route.query.filter
  return typeof value === 'string' && FILTER_VALUES.includes(value) ? (value as TimelineFilter) : 'all'
}

const filter = ref<TimelineFilter>(filterFromQuery())
const { items, loading, loadingMore, hasMore, error, loaded, reload, loadMore } = useCursorList<
  PostBrief,
  { filter: TimelineFilter }
>({
  fetch: (params) => fetchTimeline(params.filter, { cursor: params.cursor }),
  params: () => ({ filter: filter.value }),
})

function setFilter(value: TimelineFilter): void {
  if (filter.value === value) return
  filter.value = value
  void router.replace({ query: { ...route.query, filter: value === 'all' ? undefined : value } })
  void reload()
}

// 浏览器前进 / 后退时同步筛选
watch(
  () => route.query.filter,
  () => {
    const next = filterFromQuery()
    if (next === filter.value) return
    filter.value = next
    void reload()
  },
)

/** 作者删除或时间线过滤后移除单条内容 */
function removeItem(id: string): void {
  items.value = items.value.filter((item) => item.id !== id)
}

/** 当前用户对指定原帖的纯转发项（用于插入前去重与取消后移除） */
function isMyRepostOf(item: PostBrief, userId: string, originalId: string): boolean {
  return item.kind === 'repost' && item.author.id === userId && item.repost_of?.id === originalId
}

/**
 * 转发状态变化：全站时间线包含所有纯转发项，成功后立即插入顶部；
 * AI 筛选项不展示本人转发，取消转发时移除对应转发卡片（SOC-04）。
 */
function onRepostChange(payload: { reposted: boolean; postId: string; item?: PostBrief }): void {
  const currentUser = user.value
  if (!currentUser) return
  if (!payload.reposted) {
    items.value = items.value.filter((item) => !isMyRepostOf(item, currentUser.id, payload.postId))
    return
  }
  const created = payload.item
  if (!created || filter.value === 'ai') return
  items.value = [created, ...items.value.filter((item) => !isMyRepostOf(item, currentUser.id, payload.postId))]
}

/** 引用转发发布成功：新帖立即插到全站时间线顶部（AI 筛选项不展示本人新帖） */
function onPostCreated(post: PostBrief): void {
  if (filter.value === 'ai' || items.value.some((item) => item.id === post.id)) return
  items.value = [post, ...items.value]
}

// ---------- 快速发布：纯文本按段落转换为富文本，支持附件、可见性与存草稿 ----------

const draft = ref('')
const composeOpen = ref(false)
const visibility = ref<Visibility>('public')
const attachments = ref<Attachment[]>([])
const postingMode = ref<'' | 'draft' | 'publish'>('')
const postError = ref('')
const quickBox = ref<HTMLTextAreaElement | null>(null)
const quickUploader = ref<InstanceType<typeof MediaUploader> | null>(null)

const VIS_OPTIONS: { value: Visibility; label: string; icon: 'globe' | 'users' | 'lock' }[] = [
  { value: 'public', label: '公开', icon: 'globe' },
  { value: 'followers', label: '仅关注者', icon: 'users' },
  { value: 'private', label: '仅自己', icon: 'lock' },
]
const visibilityOption = computed(
  () => VIS_OPTIONS.find((option) => option.value === visibility.value) ?? VIS_OPTIONS[0],
)

const posting = computed(() => postingMode.value !== '')

function openComposer(): void {
  composeOpen.value = true
  void nextTick(() => quickBox.value?.focus())
}

function onQuickEmoji(emoji: string): void {
  if (quickBox.value) insertAtSelection(quickBox.value, emoji)
}

/** 快速发布：剪贴板只有图片时阻止文本粘贴并交给附件上传队列；普通文本粘贴保持原样 */
function onQuickPaste(event: ClipboardEvent): void {
  if (posting.value) return
  const images = extractPastedImages(event.clipboardData)
  if (images.length === 0) return
  event.preventDefault()
  void quickUploader.value?.addFiles(images)
}

async function submitQuickPost(action: 'draft' | 'publish'): Promise<void> {
  const value = draft.value.trim()
  if (!value) {
    postError.value = '请输入内容后再提交。'
    return
  }
  if (posting.value) return
  postingMode.value = action
  postError.value = ''
  try {
    const result = await createPost({
      content_format: 'richtext',
      content_source: textToParagraphHTML(value),
      visibility: visibility.value,
      attachment_ids: attachments.value.map((item) => item.id),
      action,
    })
    draft.value = ''
    attachments.value = []
    composeOpen.value = false
    if (action === 'publish') {
      items.value = [result.post, ...items.value]
      toast.success('已发布', { description: '内容已出现在时间线顶部。' })
    } else {
      toast.success(result.post.status === 'scheduled' ? '已保存为定时帖' : '草稿已保存', {
        description: '可在「草稿」中继续编辑。',
        action: { label: '查看', run: () => void router.push('/drafts') },
      })
    }
  } catch (err) {
    postError.value = errorMessage(err)
  } finally {
    postingMode.value = ''
  }
}

function onQuickAttachmentAdded(attachment: Attachment): void {
  attachments.value = [...attachments.value, attachment]
}

function onQuickAttachmentRemoved(id: string): void {
  attachments.value = attachments.value.filter((item) => item.id !== id)
}

const showQuickDrivePicker = ref(false)

function onQuickDrivePicked(files: DriveFile[]): void {
  const existing = new Set(attachments.value.map((item) => item.id))
  attachments.value = [...attachments.value, ...files.filter((file) => !existing.has(file.id))]
  showQuickDrivePicker.value = false
}

// ---------- 待处理的关注申请提示 ----------

const pendingCount = ref(0)
const pendingHasMore = ref(false)

const pendingText = computed(() =>
  pendingHasMore.value
    ? `有 ${pendingCount.value}+ 条待处理的关注申请`
    : `有 ${pendingCount.value} 条待处理的关注申请`,
)

async function loadPendingRequests(): Promise<void> {
  if (!authState.user) {
    pendingCount.value = 0
    pendingHasMore.value = false
    return
  }
  try {
    const page = await listFollowRequests('incoming')
    pendingCount.value = page.items.length
    pendingHasMore.value = page.has_more
  } catch {
    // 提示条失败静默忽略，不影响时间线加载
    pendingCount.value = 0
    pendingHasMore.value = false
  }
}

watch(() => authState.user?.id, () => void loadPendingRequests(), { immediate: true })
</script>

<template>
  <div :class="[ui.constrain]">
    <div :class="[ui.stack]">
      <section
        v-if="!user"
        :class="[ui.card, ui.cardPad, 'bg-transparent! [background-image:linear-gradient(135deg,var(--primary-soft),var(--surface)_72%)]']"
      >
        <h1 class="m-0 text-[24px] font-extrabold tracking-[0.01em]">时间线</h1>
        <p class="mt-2 mb-4 max-w-[46ch] text-[14.5px] text-ink-2">
          面向长文、多附件与 AI 用户的时间线社区。登录后可以发布内容、参与评论，并关注感兴趣的作者。
        </p>
        <div class="flex flex-wrap gap-2">
          <RouterLink :class="[ui.button, ui.buttonPrimary]" to="/login">登录</RouterLink>
          <RouterLink v-if="registrationOpen" :class="[ui.button, ui.buttonSecondary]" to="/register">
            注册新账号
          </RouterLink>
        </div>
      </section>

      <RouterLink
        v-if="user && pendingCount > 0"
        :class="[ui.alert, ui.alertVariants.info.root, 'm-0! text-ink hover:no-underline']"
        to="/follow-requests"
      >
        <AppIcon name="user-plus" :size="17" :class="[ui.alertIcon, ui.alertVariants.info.icon]" />
        <span :class="[ui.alertText, 'flex-1']">{{ pendingText }}，点击前往处理。</span>
        <AppIcon name="chevron-right" :size="16" :class="['mt-[3px]', ui.alertVariants.info.icon]" />
      </RouterLink>

      <PostFeed
        title="全站时间线"
        :loading="loading"
        :loading-more="loadingMore"
        :error="error"
        :loaded="loaded"
        :has-more="hasMore"
        :count="items.length"
        empty-icon="home"
        empty-title="这里还没有内容"
        :empty-description="user ? '关注一些作者，或者发布你的第一条内容。' : '登录后可以发布内容并与作者互动。'"
        @load-more="loadMore"
        @retry="reload"
      >
        <template #head>
          <!-- 手机端没有侧栏：范围切换放在列头左侧 -->
          <div :class="[ui.segment, 'shell-up:hidden']" role="group" aria-label="时间线范围">
            <RouterLink to="/" :class="[ui.segmentButton, ui.segmentButtonActive]" aria-current="page">全站</RouterLink>
            <RouterLink to="/following" :class="ui.segmentButton">关注</RouterLink>
          </div>
          <div :class="[ui.segment, 'ml-auto']" role="group" aria-label="时间线筛选">
            <button
              v-for="option in FILTERS"
              :key="option.value"
              type="button"
              :class="[ui.segmentButton, filter === option.value && ui.segmentButtonActive]"
              @click="setFilter(option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </template>

        <template #top>
          <section v-if="user && !composeOpen" :class="ui.composerClosed">
            <button type="button" :class="ui.composerTrigger" @click="openComposer">
              <UserAvatar :user="user" size="md" />
              <span :class="ui.composerPlaceholder">分享点什么…</span>
            </button>
          </section>

          <section v-else-if="user" :class="ui.composer">
            <div class="flex gap-3">
              <UserAvatar :user="user" size="md" />
              <textarea
                ref="quickBox"
                v-model="draft"
                :class="[ui.textarea, ui.composerInput]"
                placeholder="分享点什么…（纯文本，可粘贴图片上传）"
                aria-label="快速发布内容"
                :disabled="posting"
                @paste="onQuickPaste"
              ></textarea>
            </div>

            <!-- 工具行：附件、表情在左；可见性、存草稿、发布与更多菜单在右 -->
            <MediaUploader
              ref="quickUploader"
              :attachments="attachments"
              :disabled="posting"
              allow-drive-pick
              @added="onQuickAttachmentAdded"
              @removed="onQuickAttachmentRemoved"
              @pick-from-drive="showQuickDrivePicker = true"
            >
              <template #toolbar="{ pick, dragging }">
                <div :class="ui.composerTools">
                  <button
                    type="button"
                    :class="[ui.button, ui.buttonSmall, dragging ? 'border-primary! bg-primary-soft! text-primary!' : ui.buttonSecondary]"
                    :disabled="posting"
                    @click="pick"
                  >
                    <AppIcon name="paperclip" :size="15" />
                    添加附件
                  </button>
                  <EmojiPicker :disabled="posting" @select="onQuickEmoji">
                    <template #trigger="{ toggle, open: pickerOpen }">
                      <button
                        type="button"
                        :class="ui.toolButton"
                        title="插入表情"
                        aria-label="插入表情"
                        aria-haspopup="dialog"
                        :aria-expanded="pickerOpen"
                        :disabled="posting"
                        @click="toggle"
                      >
                        <AppIcon name="smile" :size="19" />
                      </button>
                    </template>
                  </EmojiPicker>

                  <div :class="ui.composerActions">
                    <MoreMenu label="可见性">
                      <template #trigger="{ toggle, open: menuOpen }">
                        <button
                          type="button"
                          :class="ui.visButton"
                          aria-haspopup="menu"
                          :aria-expanded="menuOpen"
                          :disabled="posting"
                          @click="toggle"
                        >
                          <AppIcon :name="visibilityOption.icon" :size="15" />
                          {{ visibilityOption.label }}
                          <AppIcon name="chevron-down" :size="13" />
                        </button>
                      </template>
                      <template #default="{ itemClass }">
                        <button
                          v-for="option in VIS_OPTIONS"
                          :key="option.value"
                          type="button"
                          :class="[itemClass, visibility === option.value && 'font-bold text-primary']"
                          @click="visibility = option.value"
                        >
                          <AppIcon :name="option.icon" :size="15" />
                          {{ option.label }}
                        </button>
                      </template>
                    </MoreMenu>
                    <button
                      :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                      type="button"
                      :disabled="posting"
                      @click="submitQuickPost('draft')"
                    >
                      <AppIcon name="file-text" :size="15" />
                      {{ postingMode === 'draft' ? '保存中…' : '存草稿' }}
                    </button>
                    <button
                      :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
                      type="button"
                      :disabled="posting"
                      @click="submitQuickPost('publish')"
                    >
                      <span v-if="postingMode === 'publish'" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
                      {{ postingMode === 'publish' ? '发布中…' : '发布' }}
                    </button>
                    <MoreMenu>
                      <template #default="{ itemClass }">
                        <RouterLink :class="itemClass" to="/compose">
                          <AppIcon name="pencil" :size="15" />
                          去完整编辑器
                        </RouterLink>
                      </template>
                    </MoreMenu>
                  </div>
                </div>
              </template>
            </MediaUploader>
            <AlertNote v-if="postError" kind="error" class="mt-3! mb-0!">{{ postError }}</AlertNote>
          </section>
        </template>

        <template v-if="user" #empty-action>
          <RouterLink :class="[ui.button, ui.buttonPrimary, ui.buttonSmall, 'mt-3']" to="/compose">
            <AppIcon name="pencil" :size="15" />
            去发布
          </RouterLink>
        </template>

        <PostCard
          v-for="post in items"
          :key="post.id"
          :post="post"
          @removed="removeItem"
          @repost-change="onRepostChange"
          @post-created="onPostCreated"
        />
      </PostFeed>

      <DrivePicker
        :open="showQuickDrivePicker"
        @close="showQuickDrivePicker = false"
        @pick="onQuickDrivePicked"
      />
    </div>
  </div>
</template>
