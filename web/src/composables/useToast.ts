// 全局 Toast（docs/DESIGN_SYSTEM.md §9.6）：操作成功、失败与提示的即时反馈。
// 模块级单例状态，由 ToastHost.vue 渲染；同一 key 的新提示替换旧提示，最多同时 4 条。
import { readonly, ref } from 'vue'

export type ToastKind = 'success' | 'error' | 'warning' | 'info'

export interface ToastAction {
  label: string
  run: () => void
}

export interface ToastOptions {
  kind?: ToastKind
  title: string
  description?: string
  /** 同一操作的新提示替换旧提示（例如连续收藏与取消收藏） */
  key?: string
  action?: ToastAction
  /** 自动消失时间（毫秒），默认 3600 */
  duration?: number
}

export interface ToastItem {
  id: number
  kind: ToastKind
  title: string
  description?: string
  key?: string
  action?: ToastAction
  duration: number
}

const MAX_TOASTS = 4
const DEFAULT_DURATION = 3600

const items = ref<ToastItem[]>([])
const timers = new Map<number, ReturnType<typeof setTimeout>>()
let nextId = 1

function clearTimer(id: number): void {
  const timer = timers.get(id)
  if (timer !== undefined) {
    clearTimeout(timer)
    timers.delete(id)
  }
}

export function useToast() {
  function dismiss(id: number): void {
    clearTimer(id)
    items.value = items.value.filter((item) => item.id !== id)
  }

  function schedule(item: ToastItem): void {
    clearTimer(item.id)
    timers.set(item.id, setTimeout(() => dismiss(item.id), item.duration))
  }

  /** 悬停时暂停自动消失 */
  function pause(id: number): void {
    clearTimer(id)
  }

  /** 移开后重新计时 */
  function resume(id: number): void {
    const item = items.value.find((entry) => entry.id === id)
    if (item) schedule(item)
  }

  function show(options: ToastOptions): number {
    const item: ToastItem = {
      id: nextId++,
      kind: options.kind ?? 'info',
      title: options.title,
      description: options.description,
      key: options.key,
      action: options.action,
      duration: options.duration ?? DEFAULT_DURATION,
    }
    const kept = items.value.filter((entry) => options.key === undefined || entry.key !== options.key)
    const next = [...kept, item].slice(-MAX_TOASTS)
    items.value.filter((entry) => !next.includes(entry)).forEach((entry) => clearTimer(entry.id))
    items.value = next
    schedule(item)
    return item.id
  }

  /** 执行动作并关闭提示（撤销、查看等） */
  function runAction(id: number): void {
    const item = items.value.find((entry) => entry.id === id)
    if (!item?.action) return
    dismiss(id)
    item.action.run()
  }

  /** 清空全部提示（退出登录、测试等） */
  function clear(): void {
    timers.forEach((timer) => clearTimeout(timer))
    timers.clear()
    items.value = []
  }

  function of(kind: ToastKind) {
    return (title: string, extra: Omit<ToastOptions, 'kind' | 'title'> = {}): number =>
      show({ ...extra, kind, title })
  }

  return {
    items: readonly(items),
    show,
    dismiss,
    pause,
    resume,
    runAction,
    clear,
    success: of('success'),
    error: of('error'),
    warning: of('warning'),
    info: of('info'),
  }
}
