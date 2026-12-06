// 列表筛选条件同步到地址栏（docs/DESIGN_SYSTEM.md §9.10）：刷新与回退都能保留条件。
// 约定：条件值为空串或与默认值相同时不写入地址栏。
import { reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { LocationQueryRaw } from 'vue-router'

export function useListQuery<T extends Record<string, string>>(defaults: T) {
  const route = useRoute()
  const router = useRouter()
  const filters = reactive({ ...defaults }) as T
  const keys = Object.keys(defaults) as (keyof T & string)[]

  function readQuery(): void {
    for (const key of keys) {
      const raw = route.query[key]
      const value = Array.isArray(raw) ? raw[0] : raw
      ;(filters as Record<string, string>)[key] = typeof value === 'string' && value !== '' ? value : defaults[key]
    }
  }

  // 初始化：地址栏里有值就用地址栏的
  readQuery()

  /** 把当前条件写回地址栏（replace，不新增历史记录） */
  function apply(): void {
    const query: LocationQueryRaw = { ...route.query }
    for (const key of keys) {
      const value = filters[key]
      if (value === '' || value === defaults[key]) delete query[key]
      else query[key] = value
    }
    void router.replace({ query })
  }

  function reset(): void {
    for (const key of keys) (filters as Record<string, string>)[key] = defaults[key]
  }

  const hasActive = (): boolean => keys.some((key) => filters[key] !== defaults[key])

  // 浏览器前进 / 后退时从地址栏回填
  watch(
    () => route.query,
    () => readQuery(),
  )

  return { filters, apply, reset, hasActive }
}
