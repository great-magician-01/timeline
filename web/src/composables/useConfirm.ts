// 确认对话框（docs/DESIGN_SYSTEM.md §9.7）：替代 window.confirm，返回 Promise<boolean>。
// 模块级单例状态，由 ConfirmDialog.vue 渲染；同一时间只保留一个对话框。
import { computed, ref } from 'vue'
import type { IconName } from '../components/icons'

export interface ConfirmOptions {
  title: string
  description?: string
  confirmText?: string
  cancelText?: string
  /** 危险操作：确认按钮用危险实心按钮 */
  danger?: boolean
  icon?: IconName
  /** 确认时执行的异步操作：执行期间按钮显示加载态，抛出错误时对话框保持打开 */
  action?: () => Promise<unknown> | unknown
}

export interface ConfirmState extends ConfirmOptions {
  id: number
}

interface Pending {
  state: ConfirmState
  resolve: (value: boolean) => void
}

const pending = ref<Pending | null>(null)
let trigger: HTMLElement | null = null
let nextId = 1

function rememberTrigger(): void {
  const active = typeof document !== 'undefined' ? document.activeElement : null
  trigger = active && typeof (active as HTMLElement).focus === 'function' ? (active as HTMLElement) : null
}

function settle(value: boolean): void {
  const current = pending.value
  if (!current) return
  pending.value = null
  current.resolve(value)
  // 关闭后把焦点交还触发元素
  trigger?.focus()
  trigger = null
}

export function useConfirm() {
  /** 打开确认对话框；用户确认并完成 action 后得到 true，取消得到 false */
  function confirm(options: ConfirmOptions): Promise<boolean> {
    // 上一个未关闭的对话框按取消处理
    settle(false)
    rememberTrigger()
    return new Promise<boolean>((resolve) => {
      pending.value = { state: { ...options, id: nextId++ }, resolve }
    })
  }

  return {
    state: computed<ConfirmState | null>(() => pending.value?.state ?? null),
    confirm,
    accept: () => settle(true),
    cancel: () => settle(false),
  }
}
