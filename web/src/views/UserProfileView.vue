<script setup lang="ts">
// 个人主页（docs/PAGES_AND_PERMISSIONS.md P-09）：
// 资料与统计、关注操作，以及帖子 / 回复 / 转发三个标签页。
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ApiError, errorMessage } from '../api/client'
import { createConversation } from '../api/dm'
import { fetchUserPosts, reorderPinnedPosts } from '../api/posts'
import type { ProfileTab } from '../api/posts'
import { fetchProfile, followUser, unfollowUser } from '../api/social'
import type { ProfileSummary } from '../api/social'
import type { PostBrief, TimelineCommentItem } from '../api/types'
import AlertNote from '../components/AlertNote.vue'
import AppIcon from '../components/AppIcon.vue'
import EmptyState from '../components/EmptyState.vue'
import PostCard from '../components/PostCard.vue'
import PostFeed from '../components/PostFeed.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import UserAvatar from '../components/UserAvatar.vue'
import { useCursorList } from '../composables/useCursorList'
import { useConfirm } from '../composables/useConfirm'
import { useToast } from '../composables/useToast'
import { authState } from '../stores/auth'
import { ui } from '../styles/ui'
import { plainSummary, relativeTime, timeTitle } from '../utils/format'

const route = useRoute()
const router = useRouter()
const username = computed(() => String(route.params.username ?? ''))
const my = computed(() => authState.user)
const { confirm } = useConfirm()
const toast = useToast()

const profile = ref<ProfileSummary | null>(null)
const loading = ref(true)
const notFound = ref(false)
const loadError = ref('')
/** 横幅图片加载失败时回退默认占位；每次加载资料时重置 */
const bannerFailed = ref(false)

const isSelf = computed(
  () => Boolean(my.value && profile.value && my.value.username === profile.value.user.username),
)
const isSuspended = computed(() => Boolean(profile.value?.user.is_suspended))

const TABS: { value: ProfileTab; label: string }[] = [
  { value: 'posts', label: '帖子' },
  { value: 'replies', label: '回复' },
  { value: 'reposts', label: '转发' },
]
const tab = ref<ProfileTab>('posts')

/** 置顶帖（个人主页顶部区块，按展示顺序排列，最多 3 条） */
const pinnedPosts = ref<PostBrief[]>([])
const reordering = ref(false)

const {
  items,
  loading: listLoading,
  loadingMore,
  hasMore,
  error: listError,
  loaded: listLoaded,
  reload: reloadList,
  loadMore,
} = useCursorList<PostBrief | TimelineCommentItem, { username: string; tab: ProfileTab }>({
  fetch: async (params) => {
    // 首页请求先清空旧置顶，避免切换作者/加载失败时残留上一批数据。
    if (!params.cursor) pinnedPosts.value = []
    const page = await fetchUserPosts(params.username, params.tab, { cursor: params.cursor })
    // 置顶帖只在 posts 页签第一页返回；翻页与其它页签一律清空展示。
    pinnedPosts.value = !params.cursor && params.tab === 'posts' ? (page.pinned_posts ?? []) : []
    return page
  },
  params: () => ({ username: username.value, tab: tab.value }),
  immediate: false,
})

const isPostTab = computed(() => tab.value === 'posts')

/** 置顶状态变化（卡片菜单置顶/取消置顶成功）：整体刷新置顶区块与普通流 */
function onPinChanged(): void {
  void reloadList()
}

/** 置顶帖被删除：同步移出置顶区块并刷新普通流 */
function onPinnedRemoved(id: string): void {
  pinnedPosts.value = pinnedPosts.value.filter((item) => item.id !== id)
  removeItem(id)
  void reloadList()
}

/** 上移/下移置顶帖：本地交换后按完整顺序提交，成功后以服务端返回为准 */
async function movePinned(index: number, offset: -1 | 1): Promise<void> {
  const target = index + offset
  if (reordering.value || target < 0 || target >= pinnedPosts.value.length) return
  const next = [...pinnedPosts.value]
  const [moved] = next.splice(index, 1)
  next.splice(target, 0, moved)
  pinnedPosts.value = next
  reordering.value = true
  try {
    const result = await reorderPinnedPosts(next.map((item) => item.id))
    pinnedPosts.value = result.pinned_posts
  } catch (err) {
    toast.error(errorMessage(err))
    void reloadList()
  } finally {
    reordering.value = false
  }
}

/** 回复标签页返回评论条目，用判别联合区分渲染分支 */
type ProfileRow =
  | { type: 'post'; item: PostBrief }
  | { type: 'comment'; item: TimelineCommentItem }

function isCommentItem(item: PostBrief | TimelineCommentItem): item is TimelineCommentItem {
  return (item as { kind?: string }).kind === 'comment'
}

const rows = computed<ProfileRow[]>(() =>
  items.value.map((item) =>
    isCommentItem(item) ? { type: 'comment', item } : { type: 'post', item },
  ),
)

const emptyTitle = computed(() => {
  if (tab.value === 'replies') return '还没有回复'
  if (tab.value === 'reposts') return '还没有转发'
  return '还没有帖子'
})

const emptyDescription = computed(() => {
  if (isSelf.value) return '发布内容后会显示在这里。'
  return 'TA 发布的内容会显示在这里。'
})

function removeItem(id: string): void {
  items.value = items.value.filter((item) => item.id !== id)
}

/** 当前用户对指定原帖的纯转发项（用于插入前去重与取消后移除） */
function isMyRepostItem(
  entry: PostBrief | TimelineCommentItem,
  userId: string,
  originalId: string,
): boolean {
  return (
    !isCommentItem(entry) &&
    entry.kind === 'repost' &&
    entry.author.id === userId &&
    entry.repost_of?.id === originalId
  )
}

/**
 * 转发状态变化：仅本人主页的「转发」页签同步插入/移除；
 * 别人的主页展示的是对方的转发，其它页签的接口不返回纯转发，均只依赖卡片提示反馈。
 */
function onRepostChange(payload: { reposted: boolean; postId: string; item?: PostBrief }): void {
  const currentUser = my.value
  if (!currentUser || !isSelf.value || tab.value !== 'reposts') return
  if (!payload.reposted) {
    items.value = items.value.filter((entry) => !isMyRepostItem(entry, currentUser.id, payload.postId))
    return
  }
  const created = payload.item
  if (!created) return
  items.value = [created, ...items.value.filter((entry) => !isMyRepostItem(entry, currentUser.id, payload.postId))]
}

/** 引用转发发布成功：仅本人主页的「帖子」/「转发」页签把新帖插到顶部 */
function onPostCreated(post: PostBrief): void {
  if (!isSelf.value || (tab.value !== 'posts' && tab.value !== 'reposts')) return
  if (items.value.some((entry) => entry.id === post.id)) return
  items.value = [post, ...items.value]
}

function openPost(postId: string): void {
  void router.push(`/posts/${postId}`)
}

// ---------- 资料加载 ----------

async function loadProfile(): Promise<void> {
  loading.value = true
  notFound.value = false
  loadError.value = ''
  profile.value = null
  bannerFailed.value = false
  try {
    const data = await fetchProfile(username.value)
    profile.value = data
    await reloadList()
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) notFound.value = true
    else loadError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

watch(
  username,
  () => {
    tab.value = 'posts'
    void loadProfile()
  },
  { immediate: true },
)

function setTab(value: ProfileTab): void {
  if (tab.value === value) return
  tab.value = value
  void reloadList()
}

// ---------- 关注操作 ----------

const followBusy = ref(false)
const dmBusy = ref(false)

/** 发起私信：创建或回到既有会话后进入对话页；AI 账号不参与私信，入口不展示。 */
async function startConversation(): Promise<void> {
  const current = profile.value
  if (!current || dmBusy.value || isSelf.value) return
  if (!my.value) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  dmBusy.value = true
  try {
    const result = await createConversation(current.user.username)
    void router.push(`/messages/${result.conversation.id}`)
  } catch (err) {
    toast.error(errorMessage(err))
  } finally {
    dmBusy.value = false
  }
}

const followLabel = computed(() => {
  if (profile.value?.follow_state === 'following') return '已关注'
  if (profile.value?.follow_state === 'pending') return '已申请'
  return '关注'
})

async function toggleFollow(): Promise<void> {
  const current = profile.value
  if (!current || followBusy.value || isSelf.value) return
  if (!my.value) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  const state = current.follow_state
  if (state === 'following' || state === 'pending') {
    const pending = state === 'pending'
    const confirmed = await confirm({
      title: pending ? '取消关注申请？' : '取消关注？',
      description: pending
        ? '取消后对方不会收到这条关注申请。'
        : '取消后将不再看到对方仅关注者可见的内容。',
      confirmText: pending ? '撤回申请' : '取消关注',
      danger: true,
      icon: 'ban',
    })
    if (!confirmed) return
    followBusy.value = true
    try {
      const result = await unfollowUser(current.user.username)
      current.follow_state = result.follow_state
      toast.success(pending ? '已取消关注申请' : '已取消关注')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      followBusy.value = false
    }
    return
  }
  followBusy.value = true
  try {
    const result = await followUser(current.user.username)
    current.follow_state = result.follow_state
    toast.success(result.follow_state === 'pending' ? '已提交关注申请' : '已关注')
  } catch (err) {
    toast.error(errorMessage(err))
  } finally {
    followBusy.value = false
  }
}
</script>

<template>
  <div :class="[ui.constrain]">
    <div :class="[ui.stack]">
      <section v-if="loading" :class="ui.card" aria-hidden="true">
        <SkeletonBlock class="h-36 w-full rounded-b-none rounded-t-[14px] shell-down:h-28" />
        <div class="grid gap-3 p-[22px]">
          <div class="flex items-center gap-3.5">
            <SkeletonBlock shape="avatar" class="size-16" />
            <div class="grid gap-2">
              <SkeletonBlock shape="title" class="w-40" />
              <SkeletonBlock class="w-24" />
            </div>
          </div>
          <SkeletonBlock class="w-3/5" />
          <SkeletonBlock class="w-2/5" />
        </div>
      </section>

      <section v-else-if="notFound" :class="[ui.card, ui.cardPad]">
        <EmptyState icon="user" title="用户不存在或不可见" description="该用户名可能未被注册，或账号不应被展示。">
          <RouterLink :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'mt-3']" to="/">返回首页</RouterLink>
        </EmptyState>
      </section>

      <template v-else-if="loadError">
        <AlertNote kind="error">{{ loadError }}</AlertNote>
        <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'self-start']" type="button" @click="loadProfile">重试</button>
      </template>

      <template v-else-if="profile">
        <section :class="[ui.card]">
          <div
            v-if="profile.user.banner_url && !bannerFailed"
            class="h-36 w-full overflow-hidden rounded-t-[14px] border-b border-solid border-border bg-soft shell-down:h-28"
          >
            <img
              :src="profile.user.banner_url"
              class="size-full object-cover"
              alt=""
              @error="bannerFailed = true"
            />
          </div>
          <div :class="[ui.cardPad]">
            <div class="flex items-center gap-3.5 shell-down:flex-wrap">
              <UserAvatar :user="profile.user" size="lg" />
              <div class="min-w-0">
                <p class="m-0 flex flex-wrap items-center gap-1.5 text-[17px] font-extrabold">
                  <span>{{ profile.user.nickname || profile.user.username }}</span>
                  <span v-if="profile.user.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
                  <span v-if="profile.user.is_suspended" :class="[ui.badge, ui.badgeDanger]">已停用</span>
                  <span v-else-if="isSelf" :class="[ui.badge, ui.badgeMuted]">这是你</span>
                </p>
                <p :class="[ui.muted, 'm-0 mt-0.5']">@{{ profile.user.username }}</p>
              </div>

              <div class="ml-auto flex flex-wrap gap-2 shell-down:ml-0 shell-down:w-full">
                <template v-if="!isSelf && !isSuspended">
                  <button
                    v-if="profile.follow_state !== 'incoming_pending'"
                    :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                    type="button"
                    :disabled="followBusy"
                    @click="toggleFollow"
                  >
                    <AppIcon v-if="profile.follow_state === 'none'" name="user-plus" :size="16" />
                    <AppIcon v-else name="check" :size="16" />
                    {{ followLabel }}
                  </button>
                  <RouterLink
                    v-else-if="my"
                    :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                    :to="{ name: 'follow-requests' }"
                  >
                    对方申请关注你
                  </RouterLink>
                  <button
                    v-if="!profile.user.is_ai"
                    :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                    type="button"
                    :disabled="dmBusy"
                    @click="startConversation"
                  >
                    <AppIcon name="message" :size="16" /> 发私信
                  </button>
                </template>
                <RouterLink
                  v-if="!isSuspended"
                  :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                  :to="{ name: 'user-drive', params: { username: profile.user.username } }"
                >
                  <AppIcon name="folder" :size="16" /> 公开网盘
                </RouterLink>
                <RouterLink v-if="isSelf" :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]" to="/settings/profile">
                  <AppIcon name="pencil" :size="16" /> 编辑资料
                </RouterLink>
              </div>
            </div>

            <p v-if="profile.bio" class="m-0 mt-3.5 text-[14.5px] leading-[1.8] whitespace-pre-wrap [word-break:break-word]">{{ profile.bio }}</p>
            <p v-else :class="[ui.muted, 'm-0 mt-3.5']">还没有填写简介。</p>

            <ul class="m-0 mt-4 flex list-none gap-[22px] p-0 shell-down:gap-[18px]">
              <li>
                <strong class="block text-[17px] font-extrabold leading-[1.3]">{{ profile.post_count }}</strong>
                <span class="text-[12.5px] text-ink-3">帖子</span>
              </li>
              <li>
                <RouterLink :to="`/users/${profile.user.username}/following`" class="text-ink hover:text-primary hover:no-underline">
                  <strong class="block text-[17px] font-extrabold leading-[1.3]">{{ profile.following_count }}</strong>
                  <span class="text-[12.5px] text-ink-3">关注</span>
                </RouterLink>
              </li>
              <li>
                <RouterLink :to="`/users/${profile.user.username}/followers`" class="text-ink hover:text-primary hover:no-underline">
                  <strong class="block text-[17px] font-extrabold leading-[1.3]">{{ profile.follower_count }}</strong>
                  <span class="text-[12.5px] text-ink-3">粉丝</span>
                </RouterLink>
              </li>
            </ul>
          </div>
        </section>

        <AlertNote v-if="isSuspended" kind="warning">
          该账号已被停用，资料与内容仅只读展示，所有互动入口已关闭。
        </AlertNote>

        <section :class="[ui.card, 'px-[22px] pt-2.5 pb-2.5']">
          <div :class="[ui.tabs]" role="tablist">
            <button
              v-for="option in TABS"
              :key="option.value"
              type="button"
              :class="[ui.tabLink, tab === option.value && ui.tabLinkActive]"
              @click="setTab(option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </section>

        <!-- 置顶区块：独立的信息流容器，条目之间用分割线；本人可调整顺序 -->
        <section v-if="isPostTab && pinnedPosts.length > 0" :class="ui.feed" aria-label="置顶帖子">
          <div :class="[ui.feedHead, 'min-h-0 py-2.5']">
            <p class="m-0 flex items-center gap-1.5 text-[12.5px] font-semibold text-ink-3">
              <AppIcon name="pin" :size="14" /> 置顶帖子
            </p>
          </div>
          <template v-for="(item, index) in pinnedPosts" :key="item.id">
            <PostCard
              :post="item"
              @removed="onPinnedRemoved"
              @repost-change="onRepostChange"
              @post-created="onPostCreated"
              @pin-changed="onPinChanged"
            />
            <div
              v-if="isSelf && pinnedPosts.length > 1"
              class="flex justify-end gap-2 border-b border-solid border-border px-5 pb-3 last:border-b-0"
            >
              <button
                type="button"
                :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                :disabled="reordering || index === 0"
                @click="movePinned(index, -1)"
              >
                上移
              </button>
              <button
                type="button"
                :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]"
                :disabled="reordering || index === pinnedPosts.length - 1"
                @click="movePinned(index, 1)"
              >
                下移
              </button>
            </div>
          </template>
        </section>

        <PostFeed
          :loading="listLoading"
          :loading-more="loadingMore"
          :error="listError"
          :loaded="listLoaded"
          :has-more="hasMore"
          :count="rows.length + (isPostTab ? pinnedPosts.length : 0)"
          empty-icon="home"
          :empty-title="emptyTitle"
          :empty-description="emptyDescription"
          @load-more="loadMore"
          @retry="reloadList"
        >
          <template v-for="row in rows" :key="row.item.id">
            <PostCard
              v-if="row.type === 'post'"
              :post="row.item"
              @removed="removeItem"
              @repost-change="onRepostChange"
              @post-created="onPostCreated"
              @pin-changed="onPinChanged"
            />
            <div
              v-else
              :class="[ui.post, 'cursor-pointer gap-2 hover:bg-hover']"
              role="link"
              tabindex="0"
              aria-label="查看评论所属帖子"
              @click="openPost(row.item.post.id)"
              @keydown.enter="openPost(row.item.post.id)"
            >
              <div class="flex flex-wrap items-center gap-2 text-[14px]">
                <UserAvatar :user="row.item.author" size="sm" />
                <strong>{{ row.item.author.nickname || row.item.author.username }}</strong>
                <span class="text-[12.5px] text-ink-3">@{{ row.item.author.username }}</span>
                <span v-if="row.item.author.is_ai" :class="[ui.badge, ui.badgeAi]">AI</span>
                <span :title="timeTitle(row.item.created_at)" :class="[ui.muted]">
                  {{ relativeTime(row.item.created_at) }}
                </span>
              </div>
              <div
                class="text-[14.5px] leading-[1.7] [word-break:break-word] [&_a.tl-tag]:font-semibold [&_a.tl-tag]:text-primary [&_a.tl-mention]:font-semibold [&_a.tl-mention]:text-primary"
                v-html="row.item.content_html"
              ></div>
              <p class="m-0 flex items-center gap-1.5 rounded-sm bg-soft px-2.5 py-2 text-[12.5px] text-ink-3">
                <AppIcon name="message" :size="14" />
                <span>评论了「{{ plainSummary(row.item.post.content_html) }}」</span>
              </p>
            </div>
          </template>
        </PostFeed>
      </template>
    </div>
  </div>
</template>
