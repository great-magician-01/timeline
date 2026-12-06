// 确认对话框：确认与取消、同一时间只保留一个、关闭后焦点回到触发元素
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useConfirm } from './useConfirm'

const dialog = useConfirm()

afterEach(() => {
  dialog.cancel()
  vi.unstubAllGlobals()
})

describe('useConfirm', () => {
  it('确认后得到 true，取消后得到 false', async () => {
    const first = dialog.confirm({ title: '删除这条内容？', danger: true })
    expect(dialog.state.value).toMatchObject({ title: '删除这条内容？', danger: true })
    dialog.accept()
    await expect(first).resolves.toBe(true)
    expect(dialog.state.value).toBeNull()

    const second = dialog.confirm({ title: '取消关注？' })
    dialog.cancel()
    await expect(second).resolves.toBe(false)
    expect(dialog.state.value).toBeNull()
  })

  it('同一时间只保留一个对话框：后开的使先开的按取消处理', async () => {
    const first = dialog.confirm({ title: 'A' })
    const second = dialog.confirm({ title: 'B' })
    await expect(first).resolves.toBe(false)
    expect(dialog.state.value?.title).toBe('B')

    dialog.accept()
    await expect(second).resolves.toBe(true)
  })

  it('关闭后把焦点交还触发元素', async () => {
    const button = { focus: vi.fn() }
    vi.stubGlobal('document', { activeElement: button })

    const result = dialog.confirm({ title: '删除？' })
    dialog.cancel()
    await result

    expect(button.focus).toHaveBeenCalledOnce()
  })

  it('没有打开的对话框时确认与取消都是空操作', () => {
    expect(() => {
      dialog.accept()
      dialog.cancel()
    }).not.toThrow()
    expect(dialog.state.value).toBeNull()
  })
})
