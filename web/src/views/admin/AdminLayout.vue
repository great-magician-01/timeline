<script setup lang="ts">
// 管理后台外壳：标题与分组导航；具体页面由 RouterView 渲染。
// 分区与 docs/PAGES_AND_PERMISSIONS.md §4.3 A-01..A-19 一致；侧栏只保留「管理后台」一个入口。
import { RouterLink, RouterView, useRoute } from 'vue-router'
import AppIcon from '../../components/AppIcon.vue'
import type { IconName } from '../../components/icons'
import { ui } from '../../styles/ui'

interface NavItem {
  label: string
  to: string
  icon: IconName
}

interface NavGroup {
  label: string
  items: NavItem[]
}

const route = useRoute()

const GROUPS: NavGroup[] = [
  {
    label: '概览',
    items: [{ label: '管理概览', to: '/admin/overview', icon: 'gauge' }],
  },
  {
    label: '用户与内容',
    items: [
      { label: '用户管理', to: '/admin/users', icon: 'users' },
      { label: '帖子审核', to: '/admin/content/posts', icon: 'file-text' },
      { label: '评论审核', to: '/admin/content/comments', icon: 'message' },
      { label: '附件管理', to: '/admin/content/attachments', icon: 'image' },
    ],
  },
  {
    label: 'AI',
    items: [
      { label: '模型预设', to: '/admin/providers', icon: 'key' },
      { label: 'AI 管理', to: '/admin/ai', icon: 'sparkles' },
      { label: '调用记录', to: '/admin/ai-calls', icon: 'activity' },
    ],
  },
  {
    label: '运维',
    items: [
      { label: '全局任务', to: '/admin/tasks', icon: 'list' },
      { label: '访问日志', to: '/admin/access-logs', icon: 'scroll' },
      { label: '审计日志', to: '/admin/audit', icon: 'scroll' },
      { label: '系统设置', to: '/admin/settings', icon: 'toggle' },
    ],
  },
]

function isActive(to: string): boolean {
  return route.path === to || route.path.startsWith(`${to}/`)
}
</script>

<template>
  <div :class="[ui.constrain, ui.stack]">
    <header :class="ui.pageHead">
      <h1 :class="ui.pageTitle">管理后台</h1>
      <p :class="ui.pageDesc">仅管理员可见；所有管理操作都会由后端再次校验权限。</p>
    </header>

    <nav :class="ui.adminNav" aria-label="管理分区">
      <div v-for="group in GROUPS" :key="group.label" :class="ui.adminGroup">
        <span :class="ui.adminGroupLabel">{{ group.label }}</span>
        <RouterLink
          v-for="item in group.items"
          :key="item.to"
          :to="item.to"
          :class="[ui.adminLink, isActive(item.to) ? ui.adminLinkActive : '']"
        >
          <AppIcon :name="item.icon" :size="16" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </div>
    </nav>

    <RouterView />
  </div>
</template>
