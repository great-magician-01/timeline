// 站点公开配置：加载成功/失败、请求去重与重试、注册入口开放条件
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { getAuthConfig } = vi.hoisted(() => ({ getAuthConfig: vi.fn() }))

vi.mock('../api/auth', () => ({ getAuthConfig }))

let site: typeof import('./site')

beforeEach(async () => {
  vi.resetModules()
  vi.clearAllMocks()
  site = await import('./site')
})

describe('loadSiteConfig', () => {
  it('加载成功写入注册开关', async () => {
    getAuthConfig.mockResolvedValue({ registration_enabled: false })

    await site.loadSiteConfig()

    expect(site.siteState.registrationEnabled).toBe(false)
    expect(site.siteState.ready).toBe(true)
    expect(site.registrationOpen.value).toBe(false)
  })

  it('开放注册时入口开放', async () => {
    getAuthConfig.mockResolvedValue({ registration_enabled: true })

    await site.loadSiteConfig()

    expect(site.siteState.registrationEnabled).toBe(true)
    expect(site.registrationOpen.value).toBe(true)
  })

  it('并发调用共享同一次请求', async () => {
    let resolve!: (value: { registration_enabled: boolean }) => void
    getAuthConfig.mockImplementationOnce(() => new Promise((r) => { resolve = r }))

    const first = site.loadSiteConfig()
    const second = site.loadSiteConfig()
    resolve({ registration_enabled: true })
    await Promise.all([first, second])

    expect(getAuthConfig).toHaveBeenCalledTimes(1)
  })

  it('读取失败保持默认开放，并允许再次调用重试', async () => {
    getAuthConfig.mockRejectedValueOnce(new Error('offline'))
    await site.loadSiteConfig()
    expect(site.siteState.ready).toBe(true)
    expect(site.registrationOpen.value).toBe(true)

    getAuthConfig.mockResolvedValueOnce({ registration_enabled: false })
    await site.loadSiteConfig()
    expect(site.registrationOpen.value).toBe(false)
  })
})
