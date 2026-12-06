<script setup lang="ts" generic="T extends object">
// 数据表格（docs/DESIGN_SYSTEM.md §9.10）：表头吸顶、操作列吸右、复选框与批量操作条；
// 首屏用骨架行，错误优先于空态；窄屏转为卡片（标签在左、值在右）。
import SkeletonBlock from './SkeletonBlock.vue'
import { ui } from '../styles/ui'

export interface TableColumn {
  key: string
  label: string
  /** 数值列右对齐并使用等宽数字 */
  align?: 'left' | 'right'
}

const props = withDefaults(
  defineProps<{
    columns: TableColumn[]
    items: T[]
    /** 行标识；默认取 item.id */
    rowKey?: (item: T) => string
    loading?: boolean
    loadingMore?: boolean
    /** 错误文案，空串表示没有错误 */
    error?: string
    hasMore?: boolean
    total?: number
    selectable?: boolean
    selected?: string[]
    skeletonRows?: number
  }>(),
  {
    rowKey: undefined,
    loading: false,
    loadingMore: false,
    error: '',
    hasMore: false,
    total: 0,
    selectable: false,
    selected: () => [],
    skeletonRows: 6,
  },
)

const emit = defineEmits<{
  (event: 'load-more'): void
  (event: 'retry'): void
  (event: 'update:selected', value: string[]): void
}>()

const keyOf = (item: T): string =>
  props.rowKey ? props.rowKey(item) : String((item as { id?: unknown }).id)

/** 未提供 #cell 插槽时的回退：按列 key 取值 */
const cellValue = (item: T, key: string): unknown => (item as Record<string, unknown>)[key]

const isSelected = (item: T): boolean => props.selected.includes(keyOf(item))
const allSelected = (): boolean => props.items.length > 0 && props.items.every(isSelected)

function toggle(id: string): void {
  emit(
    'update:selected',
    props.selected.includes(id) ? props.selected.filter((entry) => entry !== id) : [...props.selected, id],
  )
}

function toggleAll(): void {
  const ids = props.items.map(keyOf)
  emit('update:selected', allSelected() ? props.selected.filter((id) => !ids.includes(id)) : [...new Set([...props.selected, ...ids])])
}

function clear(): void {
  emit('update:selected', [])
}
</script>

<template>
  <section :class="ui.tableCard">
    <div v-if="$slots.filters" :class="ui.filterBar"><slot name="filters" /></div>

    <div v-if="loading" :class="ui.tableWrap" aria-hidden="true">
      <table :class="ui.table">
        <tbody>
          <tr v-for="index in skeletonRows" :key="index" :class="ui.tr">
            <td v-if="selectable" :class="[ui.td, 'w-10 pr-0']"><SkeletonBlock class="h-3.5 w-3.5" /></td>
            <td v-for="column in columns" :key="column.key" :class="ui.td">
              <SkeletonBlock class="h-3 w-20" />
            </td>
            <td v-if="$slots.actions" :class="[ui.td, ui.tdActions]"><SkeletonBlock class="h-3 w-12" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-else-if="error && items.length === 0" class="grid justify-items-center gap-2 px-6 py-14 text-center">
      <p class="m-0 text-[15px] font-bold text-ink">列表加载失败</p>
      <p class="m-0 max-w-[38ch] text-[13.5px] text-ink-3">{{ error }}</p>
      <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall, 'mt-3']" type="button" @click="emit('retry')">
        重试
      </button>
    </div>

    <div v-else-if="items.length === 0" :class="ui.empty">
      <slot name="empty">没有匹配的记录</slot>
    </div>

    <template v-else>
      <div :class="ui.tableWrap">
        <table :class="ui.table">
          <thead :class="ui.thead">
            <tr>
              <th v-if="selectable" :class="[ui.th, 'w-10 pr-0']">
                <label :class="ui.check">
                  <input type="checkbox" :checked="allSelected()" aria-label="全选本页" @change="toggleAll" />
                </label>
              </th>
              <th
                v-for="column in columns"
                :key="column.key"
                :class="[ui.th, column.align === 'right' && 'text-right']"
              >
                {{ column.label }}
              </th>
              <th v-if="$slots.actions" :class="[ui.th, ui.thActions]">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="keyOf(item)"
              :class="[ui.tr, isSelected(item) && ui.trSelected]"
            >
              <td v-if="selectable" :class="[ui.td, 'w-10 pr-0']">
                <span :class="ui.tdLabel">选择</span>
                <label :class="ui.check">
                  <input
                    type="checkbox"
                    :checked="isSelected(item)"
                    aria-label="选择该行"
                    @change="toggle(keyOf(item))"
                  />
                </label>
              </td>
              <td
                v-for="column in columns"
                :key="column.key"
                :class="[ui.td, column.align === 'right' && 'text-right tabular-nums']"
              >
                <span :class="ui.tdLabel">{{ column.label }}</span>
                <span :class="ui.tdValue">
                  <slot name="cell" :item="item" :column="column">{{ cellValue(item, column.key) }}</slot>
                </span>
              </td>
              <td v-if="$slots.actions" :class="[ui.td, ui.tdActions]">
                <slot name="actions" :item="item" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div :class="ui.tableFoot">
        <span>显示 {{ items.length }} 条<template v-if="total"> · 共 {{ total }} 条</template></span>
        <span class="ml-auto"></span>
        <button
          v-if="hasMore && !loadingMore"
          :class="[ui.button, ui.buttonGhost, ui.buttonSmall]"
          type="button"
          @click="emit('load-more')"
        >
          加载更多
        </button>
        <span v-else-if="loadingMore" :class="[ui.loadingRow, 'p-0!']">
          <span :class="ui.spinner" aria-hidden="true"></span> 正在加载…
        </span>
        <span v-else>已加载全部</span>
      </div>
      <p v-if="error" :class="[ui.alert, ui.alertVariants.error.root, 'mx-4 mb-4']">{{ error }}</p>

      <div v-if="selectable && selected.length > 0" :class="ui.bulkBar">
        <span>已选 {{ selected.length }} 项</span>
        <slot name="bulk" :count="selected.length" :clear="clear" />
        <button :class="[ui.button, ui.buttonSecondary, ui.buttonSmall]" type="button" @click="clear">
          取消选择
        </button>
      </div>
    </template>
  </section>
</template>
