// 乐观更新：先应用、成功校正、失败回滚并提示
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { runOptimistic } from './useOptimistic'

describe('runOptimistic', () => {
  it('立即应用界面变更，成功后用服务端结果校正', async () => {
    const order: string[] = []
    const result = await runOptimistic({
      apply: () => order.push('apply'),
      revert: () => order.push('revert'),
      request: async () => {
        order.push('request')
        return { liked: true, like_count: 7 }
      },
      settle: (state) => order.push('settle:' + state.like_count),
    })

    expect(order).toEqual(['apply', 'request', 'settle:7'])
    expect(result).toEqual({ liked: true, like_count: 7 })
  })

  it('失败时回滚并提示，不调用 settle', async () => {
    const apply = vi.fn()
    const revert = vi.fn()
    const settle = vi.fn()
    const onError = vi.fn()

    const result = await runOptimistic({
      apply,
      revert,
      settle,
      onError,
      request: () => Promise.reject(new ApiError(429, 'rate_limited', '操作过于频繁，请稍后再试')),
    })

    expect(apply).toHaveBeenCalledOnce()
    expect(revert).toHaveBeenCalledOnce()
    expect(settle).not.toHaveBeenCalled()
    expect(onError).toHaveBeenCalledWith('操作过于频繁，请稍后再试')
    expect(result).toBeNull()
  })

  it('settle 抛错不会触发回滚（请求本身已成功）', async () => {
    const revert = vi.fn()
    await expect(
      runOptimistic({
        apply: () => {},
        revert,
        request: async () => 1,
        settle: () => {
          throw new Error('界面更新失败')
        },
      }),
    ).rejects.toThrow('界面更新失败')
    expect(revert).not.toHaveBeenCalled()
  })
})
