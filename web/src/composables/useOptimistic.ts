// 乐观更新（docs/DESIGN_SYSTEM.md §6.4）：先改界面，再发请求；失败回滚并提示，成功后以服务端结果为准。
import { errorMessage } from '../api/client'

export interface OptimisticOptions<T> {
  /** 立即应用到界面 */
  apply: () => void
  /** 请求失败时撤销 apply */
  revert: () => void
  request: () => Promise<T>
  /** 请求成功：用服务端结果校正界面 */
  settle?: (result: T) => void
  /** 请求失败：提示用户 */
  onError?: (message: string) => void
}

/** 执行一次乐观更新；成功返回服务端结果，失败返回 null */
export async function runOptimistic<T>(options: OptimisticOptions<T>): Promise<T | null> {
  options.apply()
  let result: T
  try {
    result = await options.request()
  } catch (err) {
    options.revert()
    options.onError?.(errorMessage(err))
    return null
  }
  // 请求已经成功：即使界面校正抛错也不回滚，避免界面与服务端状态不一致
  options.settle?.(result)
  return result
}
