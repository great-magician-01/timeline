<script setup lang="ts">
// 帖子详情（docs/PAGES_AND_PERMISSIONS.md P-07）：
// 正文、附件、引用、作者关注入口、互动栏、评论与楼中楼回复；顶部提供返回上一页入口。
// 所有权限提示只做展示，实际授权由后端逐个接口执行。
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ApiError, errorMessage } from '../api/client'
import { getPost } from '../api/posts'
import {
  bookmarkPost,
  createComment,
  fetchProfile,
  followUser,
  likePost,
  listComments,
  unbookmarkPost,
  unfollowUser,
  unlikePost,
} from '../api/social'
import type { Comment, FollowState, PostBrief, PostDetail } from '../api/types'
import AlertNote from '../components/AlertNote.vue'
import AppIcon from '../components/AppIcon.vue'
import AttachmentGallery from '../components/AttachmentGallery.vue'
import CommentItem from '../components/CommentItem.vue'
import EmojiPicker from '../components/EmojiPicker.vue'
import EmptyState from '../components/EmptyState.vue'
import PostActionMenu from '../components/PostActionMenu.vue'
import RepostDialog from '../components/RepostDialog.vue'
import type { RepostDialogResult } from '../components/RepostDialog.types'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import SkeletonPost from '../components/SkeletonPost.vue'
import UserAvatar from '../components/UserAvatar.vue'
import { useBackNavigation } from '../composables/useBackNavigation'
import { useConfirm } from '../composables/useConfirm'
import { useCursorList } from '../composables/useCursorList'
import { runOptimistic } from '../composables/useOptimistic'
import { useToast } from '../composables/useToast'
import { authState } from '../stores/auth'
import { ui } from '../styles/ui'
import { insertAtSelection } from '../utils/emoji'
import { relativeTime, timeTitle } from '../utils/format'
import { textToParagraphHTML } from '../utils/text'

const route = useRoute()
const router = useRouter()
const { goBack } = useBackNavigation()
const toast = useToast()
const { confirm } = useConfirm()
const my = computed(() => authState.user)
const postId = computed(() => String(route.params.postId ?? ''))

const post = ref<PostDetail | null>(null)
const loading = ref(true)
const notFound = ref(false)
const loadError = ref('')

/** 转发项兜底：详情理论上不返回转发包装，出现时展示原帖内容 */
const target = computed<PostBrief | null>(() => {
  const current = post.value
  if (!current) return null
  if (current.kind === 'repost' && current.repost_of) return current.repost_of
  return current
})

const liked = ref(false)
const likeCount = ref(0)
const reposted = ref(false)
const repostCount = ref(0)
const bookmarked = ref(false)
/** 忙碌态按按钮独立：点赞进行中只禁用点赞（docs/DESIGN_SYSTEM.md §6.4） */
const likeBusy = ref(false)
const bookmarkBusy = ref(false)
const likePop = ref(false)
/** 转发弹窗开关：留空为纯转发、填写内容为引用转发 */
const repostOpen = ref(false)

const visibilityLabel = computed(() => {
  if (target.value?.visibility === 'followers') return '仅关注者可见'
  if (target.value?.visibility === 'private') return '仅自己可见'
  return '公开'
})

const visibilityClass = computed(() =>
  target.value?.visibility === 'public' ? ui.badgeMuted : '',
)

const isAuthor = computed(() =>
  Boolean(my.value && target.value && my.value.id === target.value.author.id),
)
/** 停用账号内容只读：隐藏点赞、评论、转发、引用入口（docs/PAGES_AND_PERMISSIONS.md E-03） */
const authorSuspended = computed(() => target.value?.author.is_suspended === true)
const canShare = computed(
  () => Boolean(my.value) && !authorSuspended.value && target.value?.visibility === 'public',
)

const shareHint = computed(() => {
  if (!my.value) return '登录后可以转发或引用'
  if (authorSuspended.value) return '作者已停用，互动入口已关闭'
  if (target.value?.visibility !== 'public') return '仅公开帖子可以转发或引用'
  return ''
})

// ---------- 作者关注状态 ----------

const authorFollow = ref<FollowState | null>(null)
const followBusy = ref(false)

const showFollowButton = computed(
  () =>
    Boolean(my.value) &&
    !isAuthor.value &&
    authorFollow.value !== null &&
    authorFollow.value !== 'incoming_pending' &&
    !target.value?.author.is_suspended,
)

const followLabel = computed(() => {
  if (authorFollow.value === 'following') return '已关注'
  if (authorFollow.value === 'pending') return '已申请'
  return '关注'
})

/** 已关注 / 已申请用次级按钮，未关注用主按钮 */
const followVariant = computed(() =>
  authorFollow.value === 'following' || authorFollow.value === 'pending'
    ? ui.buttonSecondary
    : ui.buttonPrimary,
)

async function loadFollowState(data: PostDetail, current: number): Promise<void> {
  if (!my.value || my.value.id === data.author.id) {
    authorFollow.value = null
    return
  }
  if (data.author_follow_state) {
    authorFollow.value = data.author_follow_state
    return
  }
  // 详情未返回关注状态时退回资料接口，失败则不展示关注按钮
  try {
    const state = (await fetchProfile(data.author.username)).follow_state
    if (current === loadSequence) authorFollow.value = state
  } catch {
    if (current === loadSequence) authorFollow.value = null
  }
}

async function toggleFollow(): Promise<void> {
  const current = target.value
  if (!current || followBusy.value) return
  if (authorFollow.value === 'following' || authorFollow.value === 'pending') {
    const cancelled = await confirm({
      title: authorFollow.value === 'pending' ? '取消关注申请？' : '取消关注？',
      description: '取消后对方将无法查看你的「仅关注者」内容。',
      confirmText: '取消关注',
      danger: true,
      icon: 'user',
    })
    if (!cancelled) return
    followBusy.value = true
    try {
      authorFollow.value = (await unfollowUser(current.author.username)).follow_state
      toast.info('已取消关注')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      followBusy.value = false
    }
    return
  }
  followBusy.value = true
  try {
    authorFollow.value = (await followUser(current.author.username)).follow_state
    toast.success(
      authorFollow.value === 'pending' ? '已发送关注申请' : '已关注 @' + current.author.username,
    )
  } catch (err) {
    toast.error(errorMessage(err))
  } finally {
    followBusy.value = false
  }
}

// ---------- 详情加载 ----------

/** 请求序号：快速切换 :postId 时作废旧响应，避免旧帖子覆盖新帖子 */
let loadSequence = 0

async function loadPost(): Promise<void> {
  const current = ++loadSequence
  loading.value = true
  notFound.value = false
  loadError.value = ''
  post.value = null
  authorFollow.value = null
  try {
    const data = await getPost(postId.value)
    if (current !== loadSequence) return
    post.value = data.post
    liked.value = data.post.viewer_state.liked
    likeCount.value = data.post.like_count
    reposted.value = data.post.viewer_state.reposted
    repostCount.value = data.post.repost_count
    bookmarked.value = data.post.viewer_state.bookmarked
    await loadFollowState(data.post, current)
    // 过期响应不触发评论加载，避免用旧帖子 id 拉评论
    if (current !== loadSequence) return
    void reloadComments()
  } catch (err) {
    if (current !== loadSequence) return
    if (err instanceof ApiError && err.status === 404) notFound.value = true
    else loadError.value = errorMessage(err)
  } finally {
    if (current === loadSequence) loading.value = false
  }
}

// 详情加载放在脚本末尾（loadPost 依赖下面声明的评论列表状态）

// ---------- 互动 ----------

function popLike(): void {
  likePop.value = true
  window.setTimeout(() => {
    likePop.value = false
  }, 340)
}

async function toggleLike(): Promise<void> {
  const current = target.value
  if (!current || likeBusy.value || authorSuspended.value) return
  if (!my.value) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  const wasLiked = liked.value
  const wasCount = likeCount.value
  likeBusy.value = true
  if (!wasLiked) popLike()
  await runOptimistic({
    apply: () => {
      liked.value = !wasLiked
      likeCount.value = wasCount + (wasLiked ? -1 : 1)
    },
    revert: () => {
      liked.value = wasLiked
      likeCount.value = wasCount
    },
    request: () => (wasLiked ? unlikePost(current.id) : likePost(current.id)),
    settle: (result) => {
      liked.value = result.liked
      likeCount.value = result.like_count
    },
    onError: (message) => toast.error(message),
  })
  likeBusy.value = false
}

/** 打开转发弹窗：留空为纯转发，填写内容发布引用转发 */
function openRepostDialog(): void {
  if (!canShare.value) return
  repostOpen.value = true
}

/** 收藏/取消收藏（私有阅读清单；归属调整在「我的收藏」页进行） */
async function toggleBookmark(): Promise<void> {
  const current = target.value
  if (!current || bookmarkBusy.value || authorSuspended.value) return
  if (!my.value) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  const wasBookmarked = bookmarked.value
  const key = 'bookmark:' + current.id
  bookmarkBusy.value = true
  const result = await runOptimistic({
    apply: () => {
      bookmarked.value = !wasBookmarked
    },
    revert: () => {
      bookmarked.value = wasBookmarked
    },
    request: () =>
      wasBookmarked ? unbookmarkPost(current.id) : bookmarkPost(current.id),
    settle: (state) => {
      bookmarked.value = state.bookmarked
    },
    onError: (message) => toast.error(message),
  })
  bookmarkBusy.value = false
  if (!result) return
  if (result.bookmarked) {
    toast.success('已收藏', {
      description: '可在「我的收藏」查看。',
      key,
      action: { label: '查看', run: () => void router.push('/bookmarks') },
    })
  } else {
    toast.info('已取消收藏', {
      key,
      action: { label: '撤销', run: () => void toggleBookmark() },
    })
  }
}

/** 转发弹窗完成：更新本地状态并提示；详情页不插入新列表项 */
function onRepostCompleted(payload: RepostDialogResult): void {
  repostOpen.value = false
  if (payload.kind === 'pure') {
    reposted.value = payload.result.reposted
    repostCount.value = payload.result.repost_count
    toast.success('已转发到你的主页', { description: '可在个人主页「转发」页签查看。' })
    return
  }
  if (payload.kind === 'unrepost') {
    reposted.value = payload.result.reposted
    repostCount.value = payload.result.repost_count
    toast.info('已取消转发')
    return
  }
  toast.success('已发布引用转发')
}

function quotePost(): void {
  const current = target.value
  if (!current || !canShare.value) return
  void router.push({ name: 'compose', query: { quote: current.id } })
}

/** 更多菜单删除成功：详情页不再存在，返回首页 */
async function onPostRemoved(): Promise<void> {
  toast.success('已删除')
  await router.push('/')
}

// ---------- 评论 ----------

const {
  items: commentItems,
  loading: commentsLoading,
  loadingMore: commentsLoadingMore,
  hasMore: commentsHasMore,
  error: commentsError,
  loaded: commentsLoaded,
  reload: reloadComments,
  loadMore: loadMoreComments,
} = useCursorList<Comment, { postId: string }>({
  fetch: (params) => listComments(params.postId, { cursor: params.cursor }),
  params: () => ({ postId: postId.value }),
  immediate: false,
})

const commentText = ref('')
const replyTarget = ref<Comment | null>(null)
const commentSubmitting = ref(false)
const commentError = ref('')
const commentBox = ref<HTMLTextAreaElement | null>(null)

function onCommentEmoji(emoji: string): void {
  if (commentBox.value) insertAtSelection(commentBox.value, emoji)
}

function startReply(comment: Comment): void {
  if (!my.value) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  replyTarget.value = comment
  void nextTick(() => commentBox.value?.focus())
}

async function submitComment(): Promise<void> {
  const value = commentText.value.trim()
  if (!value) {
    commentError.value = '请输入评论内容。'
    return
  }
  if (commentSubmitting.value) return
  commentSubmitting.value = true
  commentError.value = ''
  try {
    const reply = replyTarget.value
    const { comment } = await createComment(postId.value, {
      content_format: 'richtext',
      content_source: textToParagraphHTML(value),
      ...(reply ? { parent_comment_id: reply.id } : {}),
    })
    commentText.value = ''
    replyTarget.value = null
    // 新评论立即出现在列表里，不再整表重载
    if (reply) {
      const parent = commentItems.value.find((item) => item.id === reply.id)
      if (parent) {
        commentItems.value = commentItems.value.map((item) =>
          item.id === reply.id
            ? {
                ...item,
                reply_preview: [...(item.reply_preview ?? []), comment],
                reply_count: item.reply_count + 1,
              }
            : item,
        )
      } else {
        // 父评论不在当前页（例如在更早的分页里）：退回整表重载
        await reloadComments()
      }
    } else {
      commentItems.value = [comment, ...commentItems.value]
    }
    if (post.value) post.value = { ...post.value, comment_count: post.value.comment_count + 1 }
  } catch (err) {
    commentError.value = errorMessage(err)
  } finally {
    commentSubmitting.value = false
  }
}

const canManage = computed(() => {
  const current = post.value
  if (!current) return false
  return Boolean(current.can_edit || current.can_delete || current.can_view_history)
})

// 路由参数变化（含首次进入）时加载详情，成功后按需加载评论首屏
watch(postId, () => void loadPost(), { immediate: true })
</script>

<template>
  <div :class="[ui.constrain]">
    <!-- 吸顶返回条：优先回退浏览器历史并恢复原滚动位置；无站内上一页时回到首页 -->
    <div
      class="sticky top-0 z-10 mb-3 flex h-12 items-center gap-2 rounded-lg border border-solid border-border bg-glass px-2 shadow-card backdrop-blur-[10px] shell-down:top-[50px] shell-down:rounded-none shell-down:border-x-0 shell-down:border-t-0 shell-down:shadow-none"
    >
      <button
        type="button"
        :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
        aria-label="返回上一页"
        @click="goBack"
      >
        <AppIcon name="arrow-left" :size="16" />
        <span>返回</span>
      </button>
      <span class="text-[14.5px] font-bold">帖子</span>
    </div>

    <div :class="[ui.stack]">
      <section v-if="loading" :class="ui.feed"><SkeletonPost /></section>

      <section v-else-if="notFound" :class="[ui.card, ui.cardPad]">
        <EmptyState icon="lock" title="内容不存在或无权访问" description="该内容可能已被删除，或你没有查看权限。">
          <RouterLink :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'mt-3']" to="/">返回首页</RouterLink>
        </EmptyState>
      </section>

      <template v-else-if="loadError">
        <AlertNote kind="error">{{ loadError }}</AlertNote>
        <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'self-start']" type="button" @click="loadPost">重试</button>
      </template>

      <template v-else-if="post && target">
        <article :class="[ui.card, 'grid gap-3 p-5']">
          <header class="flex items-center gap-2.5">
            <RouterLink :to="`/users/${target.author.username}`" class="flex min-w-0 items-center gap-2.5 text-ink hover:no-underline">
              <UserAvatar :user="target.author" size="md" />
              <span class="flex min-w-0 flex-col leading-[1.35]">
                <span class="flex items-center gap-1.5 text-[15px]">
                  <strong>{{ target.author.nickname || target.author.username }}</strong>
                  <span v-if="target.author.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
                  <span v-if="target.author.is_suspended" :class="[ui.badge, ui.badgeMuted]">已停用</span>
                </span>
                <span class="text-[12.5px] text-ink-3">@{{ target.author.username }}</span>
              </span>
            </RouterLink>

            <div class="ml-auto flex items-center gap-2">
              <button
                v-if="showFollowButton"
                :class="[ui.button, followVariant, ui.buttonSmall]"
                type="button"
                :disabled="followBusy"
                @click="toggleFollow"
              >
                {{ followLabel }}
              </button>
              <RouterLink
                v-else-if="my && !isAuthor && authorFollow === 'incoming_pending'"
                :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                to="/follow-requests"
              >
                对方申请关注你
              </RouterLink>
              <PostActionMenu
                v-if="canManage"
                :post-id="post.id"
                :can-edit="post.can_edit"
                :can-view-history="post.can_view_history"
                :can-delete="post.can_delete"
                @removed="onPostRemoved"
              />
            </div>
          </header>

          <p class="m-0 flex flex-wrap items-center gap-1.5 text-[12.5px] text-ink-3">
            <span v-if="post.kind === 'repost'" :class="[ui.muted]">转发了以下内容 ·</span>
            <RouterLink :to="`/posts/${target.id}`" :title="timeTitle(target.published_at)" class="text-ink-3">
              {{ relativeTime(target.published_at) }}
            </RouterLink>
            <span :class="[ui.badge, visibilityClass]">{{ visibilityLabel }}</span>
            <span v-if="post.status === 'draft'" :class="[ui.badge]">草稿</span>
            <span v-else-if="post.status === 'scheduled'" :class="[ui.badge]">定时发布</span>
            <span v-if="target.edited" :class="[ui.muted]">已编辑</span>
          </p>

          <AlertNote v-if="authorSuspended" kind="warning">
            该内容作者已停用，正文与评论只读展示，点赞、评论、转发与引用入口已关闭。
          </AlertNote>

          <div
            class="text-[15.5px] leading-[1.85] [word-break:break-word] [&_a.tl-tag]:font-semibold [&_a.tl-tag]:text-primary [&_a.tl-mention]:font-semibold [&_a.tl-mention]:text-primary [&_img]:max-w-full [&_img]:rounded-sm [&_pre]:m-0 [&_pre]:overflow-auto [&_pre]:rounded-sm [&_pre]:bg-soft [&_pre]:p-3 [&_pre]:text-[13px] [&_blockquote]:m-0 [&_blockquote]:border-l-[3px] [&_blockquote]:border-solid [&_blockquote]:border-border [&_blockquote]:pl-3 [&_blockquote]:text-ink-2"
            v-html="target.content_html"
          ></div>
          <AttachmentGallery :attachments="target.attachments" />

          <blockquote v-if="target.quoted_post" class="m-0 rounded-lg border border-solid border-border bg-surface-subtle px-3 py-2.5">
            <template v-if="target.quoted_post.available && target.quoted_post.post">
              <RouterLink :to="`/posts/${target.quoted_post.post.id}`" class="mb-1.5 flex items-center gap-2 text-[13.5px] text-ink hover:no-underline">
                <UserAvatar :user="target.quoted_post.post.author" size="sm" />
                <strong>{{ target.quoted_post.post.author.nickname || target.quoted_post.post.author.username }}</strong>
                <span class="text-[12.5px] text-ink-3">@{{ target.quoted_post.post.author.username }}</span>
              </RouterLink>
              <div
                class="text-[14px] leading-[1.85] [word-break:break-word] [&_a.tl-tag]:font-semibold [&_a.tl-tag]:text-primary [&_a.tl-mention]:font-semibold [&_a.tl-mention]:text-primary [&_img]:max-w-full [&_img]:rounded-sm [&_pre]:m-0 [&_pre]:overflow-auto [&_pre]:rounded-sm [&_pre]:bg-soft [&_pre]:p-3 [&_pre]:text-[13px] [&_blockquote]:m-0 [&_blockquote]:border-l-[3px] [&_blockquote]:border-solid [&_blockquote]:border-border [&_blockquote]:pl-3 [&_blockquote]:text-ink-2"
                v-html="target.quoted_post.post.content_html"
              ></div>
            </template>
            <p v-else :class="[ui.muted]">原内容不可见</p>
          </blockquote>

          <footer v-if="!authorSuspended" class="flex gap-1 -ml-[10px] border-t border-solid border-border pt-2">
            <button
              type="button"
              :class="[ui.actLike, liked && ui.actOnLike, likePop && ui.actPop]"
              :disabled="likeBusy"
              :aria-pressed="liked"
              :title="my ? '点赞' : '登录后可点赞'"
              @click="toggleLike"
            >
              <AppIcon name="heart" :size="18" />
              <span>{{ likeCount }}</span>
            </button>
            <button
              v-if="target.visibility === 'public'"
              type="button"
              :class="[ui.actPrimary, reposted && ui.actOnPrimary]"
              :disabled="!canShare"
              :title="shareHint || '转发'"
              @click="openRepostDialog"
            >
              <AppIcon name="repeat" :size="18" />
              <span>{{ repostCount }}</span>
            </button>
            <button
              type="button"
              :class="ui.actPrimary"
              :disabled="!canShare"
              :title="shareHint || '引用并附加你的看法'"
              @click="quotePost"
            >
              <AppIcon name="quote" :size="18" />
              <span>引用</span>
            </button>
            <button
              type="button"
              :class="[ui.actPrimary, bookmarked && ui.actOnBookmark]"
              :disabled="bookmarkBusy"
              :aria-pressed="bookmarked"
              :title="my ? (bookmarked ? '取消收藏' : '收藏') : '登录后可收藏'"
              @click="toggleBookmark"
            >
              <AppIcon name="bookmark" :size="18" />
              <span v-if="bookmarked">已收藏</span>
            </button>
          </footer>
          <p v-else class="m-0 flex items-center gap-1.5 rounded-sm border-t border-solid border-border bg-soft px-2.5 py-2 text-[13px] text-ink-3">
            <AppIcon name="lock" :size="15" />
            作者已停用，互动入口已关闭
          </p>
        </article>

        <RepostDialog
          v-if="repostOpen"
          :post="target"
          :reposted="reposted"
          @close="repostOpen = false"
          @completed="onRepostCompleted"
        />

        <section :class="[ui.card, 'p-5']">
          <h2 :class="[ui.pageHead, ui.pageTitle]">评论（{{ target.comment_count }}）</h2>

          <p v-if="authorSuspended" class="m-0 mt-3 flex items-center gap-1.5 rounded-sm border-t border-solid border-border bg-soft px-2.5 py-2 text-[13px] text-ink-3">
            <AppIcon name="lock" :size="15" />
            作者已停用，评论区只读展示，不再接受新的评论或回复。
          </p>
          <template v-else-if="my">
            <div v-if="replyTarget" class="mt-3 flex items-center gap-2 rounded-sm bg-primary-soft px-3 py-1.5 text-[13px] text-ink">
              <span>回复 @{{ replyTarget.author.username }}</span>
              <button type="button" class="ml-auto inline-flex items-center gap-[3px] text-[12.5px] text-ink-2" @click="replyTarget = null">
                <AppIcon name="x" :size="14" /> 取消
              </button>
            </div>
            <div class="mt-3 grid gap-2">
              <textarea
                ref="commentBox"
                v-model="commentText"
                :class="[ui.input, ui.textarea]"
                rows="3"
                placeholder="友善地表达你的看法…"
                aria-label="评论内容"
                @keydown.ctrl.enter.prevent="submitComment"
                @keydown.meta.enter.prevent="submitComment"
              ></textarea>
              <AlertNote v-if="commentError" kind="error" class="m-0!">{{ commentError }}</AlertNote>
              <div class="flex items-center justify-between gap-2">
                <EmojiPicker :disabled="commentSubmitting" @select="onCommentEmoji">
                  <template #trigger="{ toggle, open: pickerOpen }">
                    <button
                      type="button"
                      class="flex size-[34px] items-center justify-center rounded-[8px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover:bg-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-[0.55]"
                      title="插入表情"
                      aria-label="插入表情"
                      aria-haspopup="dialog"
                      :aria-expanded="pickerOpen"
                      :disabled="commentSubmitting"
                      @click="toggle"
                    >
                      <AppIcon name="smile" :size="18" />
                    </button>
                  </template>
                </EmojiPicker>
                <button
                  :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
                  type="button"
                  :disabled="commentSubmitting"
                  @click="submitComment"
                >
                  <span v-if="commentSubmitting" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
                  {{ commentSubmitting ? '发送中…' : '发表评论' }}
                </button>
              </div>
            </div>
          </template>
          <div v-else class="mt-3 flex flex-wrap items-center justify-between gap-2.5 rounded-md border border-solid border-border bg-surface-subtle px-3.5 py-3">
            <p :class="[ui.muted, 'm-0']">登录后可以参与评论与回复。</p>
            <RouterLink
              :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]"
              :to="{ name: 'login', query: { redirect: route.fullPath } }"
            >
              登录
            </RouterLink>
          </div>

          <div v-if="commentsLoading" class="grid gap-4 pt-5" aria-hidden="true">
            <div v-for="index in 3" :key="index" class="flex items-center gap-3">
              <SkeletonBlock shape="avatar" class="size-8" />
              <div class="grid flex-1 gap-[7px]">
                <SkeletonBlock class="w-[30%]" />
                <SkeletonBlock class="w-[70%]" />
              </div>
            </div>
          </div>
          <EmptyState
            v-else-if="commentsLoaded && commentItems.length === 0"
            icon="message"
            title="还没有评论"
            description="成为第一个评论的人。"
          />
          <ul v-else class="m-0 list-none p-0">
            <CommentItem
              v-for="comment in commentItems"
              :key="comment.id"
              :comment="comment"
              @reply="startReply"
              @changed="reloadComments"
            />
          </ul>

          <div class="flex justify-center py-1">
            <button
              v-if="commentsHasMore && !commentsLoadingMore"
              :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
              type="button"
              @click="loadMoreComments"
            >
              加载更多评论
            </button>
            <p v-else-if="commentsLoadingMore" :class="[ui.loadingRow, 'p-0!']">
              <span :class="[ui.spinner]" aria-hidden="true"></span> 正在加载…
            </p>
          </div>

          <AlertNote v-if="commentsError" kind="error">{{ commentsError }}</AlertNote>
        </section>
      </template>
    </div>
  </div>
</template>
