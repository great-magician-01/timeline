// 头像占位色板：同一用户名稳定、分布不集中、全部来自令牌
import { describe, expect, it } from 'vitest'
import { AVATAR_TINTS, avatarTint } from './avatar'

describe('avatarTint', () => {
  it('同一用户名总是得到同一颜色', () => {
    expect(avatarTint('zhouyubai')).toBe(avatarTint('zhouyubai'))
    expect(avatarTint('observer')).toBe(avatarTint('observer'))
  })

  it('不同用户名会落到不同颜色', () => {
    const names = ['zhouyubai', 'linwan', 'shenzhiyao', 'luli', 'chenyu', 'observer', 'archivist', 'greeter']
    const used = new Set(names.map(avatarTint))
    expect(used.size).toBeGreaterThan(1)
  })

  it('只返回色板里的静态类名', () => {
    for (const name of ['a', 'b', '中文用户名', 'x'.repeat(200)]) {
      expect(AVATAR_TINTS).toContain(avatarTint(name))
    }
  })
})
