// 脏状态跟踪：数据源变化即标记，markSaved 复位
import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { useDirtyTracker } from './useDirtyForm'

describe('useDirtyTracker', () => {
  it('数据源变化后标记为脏，markSaved 后复位', async () => {
    const nickname = ref('周与白')
    const { dirty, markSaved } = useDirtyTracker([nickname])
    expect(dirty.value).toBe(false)

    nickname.value = '周小白'
    await nextTick()
    expect(dirty.value).toBe(true)

    markSaved()
    expect(dirty.value).toBe(false)
  })

  it('值改回原样仍视为脏（不做深度比较）', async () => {
    const bio = ref('a')
    const { dirty } = useDirtyTracker([bio])
    bio.value = 'b'
    await nextTick()
    bio.value = 'a'
    await nextTick()
    expect(dirty.value).toBe(true)
  })
})
