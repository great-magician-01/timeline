// 列表筛选条件：初始化读地址栏、apply 写回、reset 恢复默认、前进后退回填
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive } from 'vue'

const route = reactive({ query: {} as Record<string, string> })
const replace = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace }),
}))

import { useListQuery } from './useListQuery'

beforeEach(() => {
  route.query = {}
  replace.mockClear()
})

describe('useListQuery', () => {
  it('地址栏有值时用地址栏的条件，缺省用默认值', () => {
    route.query = { status: 'suspended' }
    const { filters } = useListQuery({ q: '', status: '', identity: '' })
    expect(filters).toEqual({ q: '', status: 'suspended', identity: '' })
  })

  it('apply 只写入与默认值不同的条件', () => {
    const { filters, apply, hasActive } = useListQuery({ q: '', status: '' })
    expect(hasActive()).toBe(false)
    filters.q = 'lin'
    filters.status = ''
    apply()
    expect(replace).toHaveBeenCalledWith({ query: { q: 'lin' } })
    expect(hasActive()).toBe(true)
  })

  it('reset 恢复默认值', () => {
    const { filters, reset } = useListQuery({ q: '', status: '' })
    filters.q = 'lin'
    filters.status = 'active'
    reset()
    expect(filters).toEqual({ q: '', status: '' })
  })

  it('地址栏变化（前进 / 后退）时回填条件', async () => {
    const { filters } = useListQuery({ q: '', status: '' })
    route.query = { status: 'active' }
    await nextTick()
    expect(filters.status).toBe('active')
    route.query = {}
    await nextTick()
    expect(filters.status).toBe('')
  })
})
