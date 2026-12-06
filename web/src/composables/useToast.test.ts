// 全局 Toast：自动消失、同 key 替换、撤销动作、悬停暂停与数量上限
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useToast } from './useToast'

const toast = useToast()

beforeEach(() => {
  vi.useFakeTimers()
  toast.clear()
})

afterEach(() => {
  toast.clear()
  vi.useRealTimers()
})

describe('useToast 展示与自动消失', () => {
  it('按语气展示，并在默认时长后自动消失', () => {
    toast.success('已收藏')
    expect(toast.items.value).toHaveLength(1)
    expect(toast.items.value[0]).toMatchObject({ kind: 'success', title: '已收藏' })

    vi.advanceTimersByTime(3599)
    expect(toast.items.value).toHaveLength(1)
    vi.advanceTimersByTime(1)
    expect(toast.items.value).toHaveLength(0)
  })

  it('悬停暂停计时，移开后重新计时', () => {
    const id = toast.info('已保存')
    vi.advanceTimersByTime(3000)
    toast.pause(id)
    vi.advanceTimersByTime(10000)
    expect(toast.items.value).toHaveLength(1)

    toast.resume(id)
    vi.advanceTimersByTime(3599)
    expect(toast.items.value).toHaveLength(1)
    vi.advanceTimersByTime(1)
    expect(toast.items.value).toHaveLength(0)
  })

  it('手动关闭后不再出现', () => {
    const id = toast.error('发布失败')
    toast.dismiss(id)
    vi.advanceTimersByTime(5000)
    expect(toast.items.value).toHaveLength(0)
  })
})

describe('useToast 替换与上限', () => {
  it('同一 key 的新提示替换旧提示', () => {
    const first = vi.fn()
    const second = vi.fn()
    toast.info('已收藏', { key: 'bookmark:1', action: { label: '查看', run: first } })
    toast.info('已取消收藏', { key: 'bookmark:1', action: { label: '撤销', run: second } })

    expect(toast.items.value).toHaveLength(1)
    expect(toast.items.value[0].title).toBe('已取消收藏')
    // 被替换的提示已关闭，不会再触发任何回调
    vi.advanceTimersByTime(5000)
    expect(first).not.toHaveBeenCalled()
    expect(second).not.toHaveBeenCalled()
  })

  it('不同 key 的提示并存，超过 4 条时只保留最新的', () => {
    for (const index of [1, 2, 3, 4, 5]) toast.info('提示 ' + index, { key: 'k' + index })
    expect(toast.items.value.map((item) => item.title)).toEqual(['提示 2', '提示 3', '提示 4', '提示 5'])

    vi.advanceTimersByTime(5000)
    expect(toast.items.value).toHaveLength(0)
  })
})

describe('useToast 动作', () => {
  it('动作按钮执行回调并关闭提示', () => {
    const undo = vi.fn()
    const id = toast.info('已取消收藏', { action: { label: '撤销', run: undo } })
    toast.runAction(id)
    expect(undo).toHaveBeenCalledOnce()
    expect(toast.items.value).toHaveLength(0)
  })

  it('没有动作或提示已关闭时忽略', () => {
    const run = vi.fn()
    const id = toast.info('已保存')
    toast.runAction(id)
    toast.runAction(id + 1000)
    expect(run).not.toHaveBeenCalled()
    expect(toast.items.value).toHaveLength(1)
  })
})
