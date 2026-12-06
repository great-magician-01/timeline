<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import AppIcon from './components/AppIcon.vue'
import BrandMark from './components/BrandMark.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ThemePicker from './components/ThemePicker.vue'
import ToastHost from './components/ToastHost.vue'
import UserAvatar from './components/UserAvatar.vue'
import type { IconName } from './components/icons'
import { authState } from './stores/auth'
import { startRealtime, stopRealtime } from './composables/realtime'
import { messageState, startMessagePolling, stopMessagePolling } from './stores/messages'
import { groupState, startGroupPolling, stopGroupPolling } from './stores/groups'
import { notificationState, startNotificationPolling, stopNotificationPolling } from './stores/notifications'
import { registrationOpen } from './stores/site'
import { ui } from './styles/ui'

interface NavEntry {
  label: string
  to: string
  icon: IconName
  /** 未读 / 待处理数量；0 或空时不显示角标 */
  badge?: number
}

interface NavGroup {
  label: string
  items: NavEntry[]
}

const route = useRoute()
const router = useRouter()

// 通知、私信与群聊未读轮询只对登录用户开启（三个独立接口、独立徽章）；
// SSE 实时信号与轮询并存：信号降低延迟，轮询作为断线兜底
watch(
  () => authState.user?.id,
  (id) => {
    if (id) {
      startNotificationPolling()
      startMessagePolling()
      startGroupPolling()
      startRealtime()
    } else {
      stopNotificationPolling()
      stopMessagePolling()
      stopGroupPolling()
      stopRealtime()
    }
  },
  { immediate: true },
)
onUnmounted(() => {
  stopNotificationPolling()
  stopMessagePolling()
  stopGroupPolling()
  stopRealtime()
})

const user = computed(() => authState.user)
const isAdmin = computed(() => user.value?.role === 'admin')
const isAdminRoute = computed(() => route.path.startsWith('/admin'))
/** 管理后台默认把侧栏收成图标栏，把宽度让给表格；可手动展开 */
const sideOpen = ref(false)

// 导航与 docs/PAGES_AND_PERMISSIONS.md §3 一致：游客只有时间线、搜索、登录与注册
const navGroups = computed<NavGroup[]>(() => {
  const browse: NavEntry[] = [{ label: '首页', to: '/', icon: 'home' }]
  if (!user.value) {
    browse.push({ label: '登录', to: '/login', icon: 'user' })
    // 注册关闭时隐藏入口；仍保留登录（docs/PAGES_AND_PERMISSIONS.md §3.1）
    // 空库尚未初始化时，即使关闭注册也要保留入口，保证首个超级管理员能完成初始化
    if (registrationOpen.value) browse.push({ label: '注册', to: '/register', icon: 'user-plus' })
    return [{ label: '浏览', items: browse }]
  }
  browse.push(
    { label: '关注', to: '/following', icon: 'users' },
    { label: '通知', to: '/notifications', icon: 'bell', badge: notificationState.unread },
    { label: '私信', to: '/messages', icon: 'message', badge: messageState.unread },
    { label: '群聊', to: '/groups', icon: 'users', badge: groupState.unread },
  )
  const groups: NavGroup[] = [
    { label: '浏览', items: browse },
    {
      label: '创作',
      items: [
        { label: '发布', to: '/compose', icon: 'pencil' },
        { label: '草稿', to: '/drafts', icon: 'file-text' },
        { label: '定时发布', to: '/scheduled', icon: 'calendar' },
      ],
    },
    {
      label: '我的',
      items: [
        { label: '我的收藏', to: '/bookmarks', icon: 'bookmark' },
        { label: '我的网盘', to: '/drive', icon: 'folder' },
        { label: '关注申请', to: '/follow-requests', icon: 'user-plus' },
        { label: '我的主页', to: `/users/${user.value.username}`, icon: 'user' },
      ],
    },
  ]
  // 管理后台的分区导航在后台页面内，侧栏只留一个入口
  if (isAdmin.value) groups.push({ label: '管理', items: [{ label: '管理后台', to: '/admin/overview', icon: 'shield' }] })
  return groups
})

const tabNav = computed<NavEntry[]>(() => {
  if (!user.value) {
    return [
      { label: '首页', to: '/', icon: 'home' },
      { label: '搜索', to: '/search', icon: 'search' },
      { label: '登录', to: '/login', icon: 'user' },
    ]
  }
  return [
    { label: '首页', to: '/', icon: 'home' },
    { label: '搜索', to: '/search', icon: 'search' },
    { label: '通知', to: '/notifications', icon: 'bell', badge: notificationState.unread },
    { label: '私信', to: '/messages', icon: 'message', badge: messageState.unread },
    { label: '我的', to: `/users/${user.value.username}`, icon: 'user' },
  ]
})

// 「我的」面板：补齐手机上只能从侧栏进入的入口（docs/DESIGN_SYSTEM.md §9.5）
const sheetOpen = ref(false)
const sheetItems = computed<NavEntry[]>(() => {
  const items: NavEntry[] = [
    { label: '群聊', to: '/groups', icon: 'users' },
    { label: '我的收藏', to: '/bookmarks', icon: 'bookmark' },
    { label: '我的网盘', to: '/drive', icon: 'folder' },
    { label: '草稿', to: '/drafts', icon: 'file-text' },
    { label: '定时发布', to: '/scheduled', icon: 'calendar' },
    { label: '关注申请', to: '/follow-requests', icon: 'user-plus' },
    { label: '设置', to: '/settings/profile', icon: 'sliders' },
  ]
  if (isAdmin.value) items.push({ label: '管理后台', to: '/admin/overview', icon: 'shield' })
  return items
})

watch(
  () => route.fullPath,
  () => {
    sheetOpen.value = false
  },
)

function isActive(to: string): boolean {
  if (to === '/') return route.path === '/'
  return route.path === to || route.path.startsWith(`${to}/`)
}

/** 「我的」页签的高亮范围：个人主页、设置、收藏、网盘、草稿、定时、关注申请、群聊与后台 */
const isMineActive = computed(() => {
  const paths = ['/settings', '/bookmarks', '/drive', '/drafts', '/scheduled', '/follow-requests', '/groups', '/admin']
  return paths.some((path) => route.path.startsWith(path)) || (user.value !== null && route.path.startsWith(`/users/${user.value.username}`))
})

const rail = computed(() => isAdminRoute.value && !sideOpen.value)

/** 对话页（私信、群聊）：手机端占满可视区，隐藏底部标签栏与悬浮按钮 */
const isThreadRoute = computed(() => /^\/(messages|groups)\/[^/]+$/.test(route.path))

// ---------- 全局快捷键（docs/DESIGN_SYSTEM.md §9.11）：输入框外生效 ----------

const shortcutsOpen = ref(false)
const SHORTCUTS: [string, string][] = [
  ['/', '聚焦搜索'],
  ['n', '发布新内容'],
  ['?', '打开快捷键面板'],
  ['Esc', '关闭菜单、弹窗、面板或抽屉'],
  ['Ctrl / ⌘ + Enter', '发送评论'],
  ['Enter', '发送私信（Shift + Enter 换行）'],
]

async function focusSearch(): Promise<void> {
  if (route.path !== '/search') await router.push('/search')
  // 页面过渡是先退后进：搜索框要等新页面挂载后才出现，按帧等待，最多约 600ms
  const startedAt = Date.now()
  const tryFocus = (): void => {
    const input = document.getElementById('search-input')
    if (input instanceof HTMLElement) {
      input.focus()
      return
    }
    if (Date.now() - startedAt < 600) window.setTimeout(tryFocus, 30)
  }
  tryFocus()
}

function onGlobalKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && shortcutsOpen.value) {
    shortcutsOpen.value = false
    return
  }
  const target = event.target as HTMLElement | null
  const tag = target?.tagName.toLowerCase()
  if (tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable) return
  if (event.ctrlKey || event.metaKey || event.altKey) return
  if (event.key === '/') {
    event.preventDefault()
    void focusSearch()
  } else if (event.key === 'n' && user.value) {
    event.preventDefault()
    void router.push('/compose')
  } else if (event.key === '?') {
    event.preventDefault()
    shortcutsOpen.value = true
  }
}

onMounted(() => window.addEventListener('keydown', onGlobalKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onGlobalKeydown))

const shellClass = computed(() => [
  'mx-auto grid w-full items-start gap-5 px-4 shell-down:block shell-down:max-w-none shell-down:p-0',
  isAdminRoute.value
    ? rail.value
      ? 'max-w-[1760px] grid-cols-[64px_minmax(0,1fr)]'
      : 'max-w-[1760px] grid-cols-[236px_minmax(0,1fr)]'
    : 'max-w-[clamp(940px,60vw,1760px)] grid-cols-[236px_minmax(0,1fr)]',
])
</script>

<template>
  <div>
    <!-- 壳宽度：宽屏约 3/5 视口（上限 1760px）；管理后台放开到窗口宽度；移动端由 shell-down 改为单列 -->
    <div :class="shellClass">
      <aside class="sticky top-0 flex h-screen flex-col pb-3 pt-[14px] shell-down:hidden">
        <!-- 图标栏宽度只有 64px：品牌标在上、展开按钮在下，避免品牌标被挤扁 -->
        <div :class="['flex items-center gap-2 px-[10px] py-[6px]', rail && 'flex-col gap-1 px-0']">
          <RouterLink to="/" class="flex min-w-0 items-center gap-[10px] text-ink hover:no-underline" aria-label="时间线首页">
            <BrandMark class="size-[30px] flex-none" />
            <span v-if="!rail" class="text-[17px] font-extrabold tracking-[0.04em]">时间线</span>
          </RouterLink>
          <ThemePicker v-if="!rail" class="ml-auto" />
          <button v-else type="button" :class="ui.iconButton" aria-label="展开导航" @click="sideOpen = true">
            <AppIcon name="menu" :size="18" />
          </button>
        </div>

        <RouterLink v-if="!rail" to="/search" :class="ui.sideSearch">
          <AppIcon name="search" :size="16" />
          <span>搜索</span>
          <kbd :class="[ui.kbd, 'ml-auto']">/</kbd>
        </RouterLink>

        <nav
          class="mt-[10px] flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto [scrollbar-width:thin] [scrollbar-color:transparent_transparent] hover:[scrollbar-color:var(--soft-hover)_transparent]"
          aria-label="主导航"
        >
          <div v-for="group in navGroups" :key="group.label" class="flex flex-col gap-[2px]">
            <p v-if="!rail" :class="ui.navLabel">{{ group.label }}</p>
            <RouterLink
              v-for="item in group.items"
              :key="item.to"
              :to="item.to"
              :title="item.label"
              :class="[ui.navItem, isActive(item.to) && ui.navItemActive, rail && 'justify-center px-0']"
            >
              <AppIcon :name="item.icon" :size="20" />
              <span v-if="!rail" class="truncate">{{ item.label }}</span>
              <span
                v-if="item.badge"
                :class="[ui.navBadge, rail && 'absolute right-1.5 top-0.5 ml-0 min-w-[16px] px-1 text-[10px] leading-4']"
                >{{ item.badge > 99 ? '99+' : item.badge }}</span
              >
            </RouterLink>
          </div>
        </nav>

        <div class="mt-auto pt-3">
          <p v-if="!authState.ready" :class="[ui.muted, 'mx-3 my-0']">载入中…</p>
          <div v-else-if="user" :class="[ui.account, rail && 'justify-center px-0']">
            <RouterLink
              :to="`/users/${user.username}`"
              class="flex min-w-0 flex-1 items-center gap-[10px] text-ink hover:no-underline"
            >
              <UserAvatar :user="user" size="sm" />
              <span v-if="!rail" class="flex min-w-0 flex-col leading-[1.35]">
                <span class="truncate text-[14px] font-bold">{{ user.nickname || user.username }}</span>
                <span class="truncate text-[12.5px] text-ink-3">@{{ user.username }}</span>
              </span>
            </RouterLink>
            <RouterLink
              v-if="!rail"
              to="/settings/profile"
              :class="[ui.iconButton, route.path.startsWith('/settings') && 'bg-surface text-primary shadow-card']"
              title="设置"
              aria-label="设置"
            >
              <AppIcon name="sliders" :size="18" />
            </RouterLink>
            <button v-else type="button" :class="ui.iconButton" aria-label="收起导航" @click="sideOpen = false">
              <AppIcon name="chevron-right" :size="18" />
            </button>
          </div>
          <div v-else :class="[ui.account, 'hover:bg-transparent']">
            <p :class="[ui.muted, 'm-0 flex-1 text-[12.5px] leading-[1.6]']">
              {{
                registrationOpen
                  ? '帖子、评论与 AI 功能需要登录后使用。'
                  : '注册暂时关闭；浏览公开内容无需登录。'
              }}
            </p>
            <RouterLink :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]" to="/login">登录</RouterLink>
          </div>
        </div>
      </aside>

      <header :class="ui.mobileTop">
        <RouterLink to="/" class="flex min-w-0 items-center gap-2 text-ink hover:no-underline" aria-label="时间线首页">
          <BrandMark class="size-[26px]" />
          <span class="text-[16px] font-extrabold tracking-[0.04em]">时间线</span>
        </RouterLink>
        <span class="ml-auto"></span>
        <RouterLink to="/search" :class="ui.iconButton" aria-label="搜索">
          <AppIcon name="search" :size="19" />
        </RouterLink>
        <ThemePicker />
        <button v-if="user" type="button" :class="ui.iconButton" aria-label="我的" @click="sheetOpen = true">
          <UserAvatar :user="user" size="sm" />
        </button>
        <RouterLink v-else to="/login" :class="[ui.button, ui.buttonPrimary, ui.buttonSmall]">登录</RouterLink>
      </header>

      <main
        :class="[
          'min-w-0 pb-[72px] pt-4',
          isThreadRoute
            ? 'shell-down:p-0'
            : 'shell-down:px-3 shell-down:pb-[calc(58px_+_env(safe-area-inset-bottom,0px)_+_24px)] shell-down:pt-3',
        ]"
      >
        <!-- 页面过渡：淡入并上移 4px；外层用 contents 容器保证多根节点的页面也能过渡 -->
        <RouterView v-slot="{ Component, route: viewRoute }">
          <Transition name="tl-page" mode="out-in">
            <div :key="viewRoute.path" class="contents">
              <component :is="Component" />
            </div>
          </Transition>
        </RouterView>
      </main>
    </div>

    <nav v-if="!isThreadRoute" :class="ui.mobileTabs" aria-label="底部导航">
      <template v-for="item in tabNav" :key="item.to">
        <button
          v-if="item.label === '我的'"
          type="button"
          :class="[ui.mobileTab, isMineActive && ui.mobileTabActive]"
          @click="sheetOpen = true"
        >
          <span class="relative"><AppIcon :name="item.icon" :size="22" /></span>
          <span>我的</span>
        </button>
        <RouterLink
          v-else
          :to="item.to"
          :class="[ui.mobileTab, isActive(item.to) && ui.mobileTabActive]"
        >
          <span class="relative">
            <AppIcon :name="item.icon" :size="22" />
            <span v-if="item.badge" :class="ui.mobileTabBadge">{{ item.badge > 99 ? '99+' : item.badge }}</span>
          </span>
          <span>{{ item.label }}</span>
        </RouterLink>
      </template>
    </nav>

    <RouterLink v-if="user && !isAdminRoute && !isThreadRoute" to="/compose" :class="ui.fab" aria-label="发布">
      <AppIcon name="pencil" :size="22" />
    </RouterLink>

    <Teleport to="body">
      <Transition name="tl-scrim">
        <div v-if="sheetOpen && user" :class="ui.sheetScrim" @click.self="sheetOpen = false">
          <Transition name="tl-dialog" appear>
            <div :class="ui.sheet" role="dialog" aria-modal="true" aria-label="我的">
              <div class="mx-auto mt-2 mb-1 h-1 w-9 rounded-full bg-soft-hover"></div>
              <div class="flex items-center gap-3 px-4 pb-3 pt-2">
                <UserAvatar :user="user" size="md" />
                <span class="flex min-w-0 flex-1 flex-col leading-[1.35]">
                  <span class="truncate text-[14.5px] font-bold text-ink">{{ user.nickname || user.username }}</span>
                  <span class="truncate text-[12.5px] text-ink-3">@{{ user.username }}</span>
                </span>
                <RouterLink :to="`/users/${user.username}`" :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]">我的主页</RouterLink>
              </div>
              <div class="grid grid-cols-4 gap-1 px-3 pb-4">
                <RouterLink v-for="item in sheetItems" :key="item.to" :to="item.to" :class="ui.sheetItem">
                  <span :class="ui.sheetItemIcon"><AppIcon :name="item.icon" :size="20" /></span>
                  {{ item.label }}
                </RouterLink>
              </div>
            </div>
          </Transition>
        </div>
      </Transition>
    </Teleport>

    <Teleport to="body">
      <Transition name="tl-scrim">
        <div v-if="shortcutsOpen" :class="ui.dialogScrim" @click.self="shortcutsOpen = false">
          <Transition name="tl-dialog" appear>
            <div :class="ui.dialog" role="dialog" aria-modal="true" aria-label="快捷键">
              <div :class="ui.dialogHead">
                <div class="min-w-0 flex-1">
                  <h2 :class="ui.dialogTitle">快捷键</h2>
                  <p class="m-0 mt-[2px] text-[12.5px] text-ink-3">在输入框外生效</p>
                </div>
                <button type="button" :class="ui.iconButton" aria-label="关闭" @click="shortcutsOpen = false">
                  <AppIcon name="x" :size="16" />
                </button>
              </div>
              <div :class="ui.dialogBody">
                <dl class="m-0 grid grid-cols-[auto_1fr] items-center gap-[10px] text-[13.5px]">
                  <template v-for="entry in SHORTCUTS" :key="entry[0]">
                    <dt><kbd :class="ui.kbd">{{ entry[0] }}</kbd></dt>
                    <dd class="m-0">{{ entry[1] }}</dd>
                  </template>
                </dl>
              </div>
            </div>
          </Transition>
        </div>
      </Transition>
    </Teleport>

    <!-- 全局反馈：Toast 与确认对话框各挂载一次（docs/DESIGN_SYSTEM.md §9.6、§9.7） -->
    <ToastHost />
    <ConfirmDialog />
  </div>
</template>
