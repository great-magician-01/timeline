// 列表查询状态（docs/DESIGN_SYSTEM.md §9.8）：加载 → 错误 → 空 → 就绪，错误优先于空态。

export type ListState = 'loading' | 'error' | 'empty' | 'ready'

export interface ListStateInput {
  /** 首屏加载中 */
  loading: boolean
  /** 错误文案，空串表示没有错误 */
  error: string
  /** 至少完成过一次加载 */
  loaded: boolean
  /** 当前条目数 */
  count: number
}

export function listState(input: ListStateInput): ListState {
  if (input.loading) return 'loading'
  // 请求失败且没有任何条目时显示错误与重试，而不是「这里还没有内容」
  if (input.error !== '' && input.count === 0) return 'error'
  if (input.loaded && input.count === 0) return 'empty'
  return 'ready'
}
