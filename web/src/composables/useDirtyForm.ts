// 表单脏状态与离开保护（docs/DESIGN_SYSTEM.md §9.9）。
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import type { WatchSource } from 'vue'
import { useConfirm } from './useConfirm'

/** 监听一组数据源，变化即标记为「有未保存的修改」；保存或重置后调用 markSaved */
export function useDirtyTracker(sources: WatchSource[]) {
  const dirty = ref(false)
  watch(sources, () => {
    dirty.value = true
  })
  function markSaved(): void {
    dirty.value = false
  }
  return { dirty, markSaved }
}

/** 有未保存修改时，离开路由或关闭标签页前先确认 */
export function useUnsavedGuard(isDirty: () => boolean): void {
  const { confirm } = useConfirm()

  function onBeforeUnload(event: BeforeUnloadEvent): void {
    if (!isDirty()) return
    event.preventDefault()
    event.returnValue = ''
  }

  onMounted(() => window.addEventListener('beforeunload', onBeforeUnload))
  onBeforeUnmount(() => window.removeEventListener('beforeunload', onBeforeUnload))

  onBeforeRouteLeave(async () => {
    if (!isDirty()) return true
    return confirm({
      title: '放弃未保存的修改？',
      description: '当前页面的修改尚未保存，离开后会丢失。',
      confirmText: '放弃修改',
      cancelText: '留在本页',
      danger: true,
      icon: 'alert',
    })
  })
}
