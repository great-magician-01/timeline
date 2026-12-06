// 列表查询状态：加载优先、错误优先于空态、有条目时保留内容
import { describe, expect, it } from 'vitest'
import { listState } from './listState'

describe('listState', () => {
  it('首屏加载中显示骨架屏', () => {
    expect(listState({ loading: true, error: '', loaded: false, count: 0 })).toBe('loading')
  })

  it('请求失败且没有条目时显示错误，而不是空态', () => {
    expect(listState({ loading: false, error: '服务暂时不可用', loaded: false, count: 0 })).toBe('error')
  })

  it('加载完成且没有条目时显示空态', () => {
    expect(listState({ loading: false, error: '', loaded: true, count: 0 })).toBe('empty')
  })

  it('有条目时保留列表，加载更多失败也只做行内提示', () => {
    expect(listState({ loading: false, error: '', loaded: true, count: 3 })).toBe('ready')
    expect(listState({ loading: false, error: '加载更多失败', loaded: true, count: 3 })).toBe('ready')
  })

  it('切换筛选重新加载时回到加载态', () => {
    expect(listState({ loading: true, error: '', loaded: true, count: 3 })).toBe('loading')
  })
})
