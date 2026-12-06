<script setup lang="ts">
// 帖子“更多”操作菜单：编辑 / 历史版本 / 置顶 / 删除，首页卡片与帖子详情共用。
// 前端只按后端返回的 can_* 字段决定入口是否展示，实际授权仍由各个接口执行。
// 删除走全局确认对话框（docs/DESIGN_SYSTEM.md §9.7），确认期间菜单保持打开，焦点在关闭后回到触发按钮。
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import AppIcon from './AppIcon.vue'
import { apiRequest, errorMessage } from '../api/client'
import { useConfirm } from '../composables/useConfirm'
import { useToast } from '../composables/useToast'

const props = defineProps<{
  postId: string
  /** 作者可编辑 */
  canEdit?: boolean
  /** 有权查看当前帖子者可查看历史版本 */
  canViewHistory?: boolean
  /** 作者可删除 */
  canDelete?: boolean
  /** 作者可置顶/取消置顶（仅已发布帖子；置顶入口只在个人主页展示） */
  canPin?: boolean
  /** 当前是否处于置顶状态 */
  pinned?: boolean
}>()

const emit = defineEmits<{
  (event: 'removed', id: string): void
  (event: 'pin-changed', payload: { id: string; pinned: boolean }): void
}>()

const { confirm } = useConfirm()
const toast = useToast()

/** 没有任何可用操作时整个菜单不渲染 */
const hasActions = computed(() =>
  Boolean(props.canEdit || props.canViewHistory || props.canDelete || props.canPin),
)

const menuOpen = ref(false)
const pinning = ref(false)
const menuRoot = ref<HTMLElement | null>(null)
const menuTrigger = ref<HTMLButtonElement | null>(null)

const menuItemClass =
  'flex items-center gap-2 rounded-[8px] px-[10px] py-[7px] text-left text-[13.5px] text-ink hover:bg-hover hover:no-underline'
const menuItemDangerClass =
  'flex items-center gap-2 rounded-[8px] px-[10px] py-[7px] text-left text-[13.5px] text-red hover:bg-red-soft'

// ---------- 点击菜单外任意位置或按 Esc 立即收起 ----------

function isInsideMenu(event: Event): boolean {
  const root = menuRoot.value
  return root !== null && event.target instanceof Node && root.contains(event.target)
}

function onDocumentPointerDown(event: PointerEvent): void {
  if (menuOpen.value && !isInsideMenu(event)) menuOpen.value = false
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (!menuOpen.value || event.key !== 'Escape') return
  menuOpen.value = false
  // Esc 收起后把焦点交还触发按钮，键盘用户不会丢失位置
  menuTrigger.value?.focus()
}

onMounted(() => {
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
})

async function removePost(): Promise<void> {
  if (!props.canDelete) return
  const removed = await confirm({
    title: '删除这条内容？',
    description: '删除后内容不再通过普通页面展示，历史版本与附件记录仍会保留。',
    confirmText: '删除',
    danger: true,
    icon: 'trash',
    action: async () => {
      try {
        await apiRequest(`/posts/${props.postId}/delete`, { method: 'POST' })
      } catch (err) {
        toast.error(errorMessage(err))
        throw err
      }
    },
  })
  menuOpen.value = false
  if (!removed) {
    // 取消后焦点回到触发按钮，用户可以继续操作
    void nextTick(() => menuTrigger.value?.focus())
    return
  }
  emit('removed', props.postId)
}

/** 置顶/取消置顶：成功后通知父组件刷新置顶区块与卡片状态 */
async function togglePin(): Promise<void> {
  if (!props.canPin || pinning.value) return
  pinning.value = true
  try {
    await apiRequest(`/posts/${props.postId}/${props.pinned ? 'unpin' : 'pin'}`, { method: 'POST' })
    menuOpen.value = false
    emit('pin-changed', { id: props.postId, pinned: !props.pinned })
  } catch (err) {
    toast.error(errorMessage(err))
  } finally {
    pinning.value = false
  }
}
</script>

<template>
  <div v-if="hasActions" ref="menuRoot" class="relative">
    <button
      ref="menuTrigger"
      type="button"
      class="flex size-[34px] items-center justify-center rounded-[8px] text-ink-3 hover:bg-hover hover:text-ink"
      aria-label="更多操作"
      :aria-expanded="menuOpen"
      @click="menuOpen = !menuOpen"
    >
      <AppIcon name="more" :size="18" />
    </button>
    <div
      v-if="menuOpen"
      class="absolute right-0 top-[38px] z-20 grid min-w-[150px] rounded-[10px] border border-solid border-border bg-surface p-[6px] shadow-pop"
    >
      <RouterLink
        v-if="canEdit"
        :to="{ name: 'post-edit', params: { postId } }"
        :class="menuItemClass"
        @click="menuOpen = false"
      >
        <AppIcon name="pencil" :size="15" /> 编辑
      </RouterLink>
      <RouterLink
        v-if="canViewHistory"
        :to="{ name: 'post-history', params: { postId } }"
        :class="menuItemClass"
        @click="menuOpen = false"
      >
        <AppIcon name="clock" :size="15" /> 历史版本
      </RouterLink>
      <button
        v-if="canPin"
        type="button"
        :class="menuItemClass"
        :disabled="pinning"
        @click="togglePin"
      >
        <AppIcon name="pin" :size="15" /> {{ pinned ? '取消置顶' : '置顶到主页' }}
      </button>
      <button v-if="canDelete" type="button" :class="menuItemDangerClass" @click="removePost">
        <AppIcon name="trash" :size="15" /> 删除
      </button>
    </div>
  </div>
</template>
