<script setup lang="ts">
// 头像编辑弹窗（docs/DESIGN_SYSTEM.md §9.12）：裁剪填充 / 完整显示两种模式，确认后导出 512×512 方形图片交给父组件上传。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AlertNote from './AlertNote.vue'
import AppIcon from './AppIcon.vue'
import { avatarTint } from '../utils/avatar'
import {
  AVATAR_MAX_ZOOM,
  clampCropView,
  clampZoom,
  defaultCropView,
  drawAvatar,
  exportAvatarFile,
  zoomCropViewAt,
  type AvatarEditMode,
  type AvatarSource,
  type CropView,
  type ImageSize,
} from '../utils/avatarImage'
import { ui } from '../styles/ui'

const props = withDefaults(
  defineProps<{
    source: AvatarSource
    username: string
    isAi?: boolean
    isGif?: boolean
    uploading?: boolean
    error?: string
  }>(),
  { isAi: false, isGif: false, uploading: false, error: '' },
)

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'save', file: File): void
}>()

const STAGE_PIXELS = 720
const PREVIEW_LARGE_PIXELS = 128
const PREVIEW_MEDIUM_PIXELS = 80
const PREVIEW_SMALL_PIXELS = 48

const imageSize: ImageSize = { width: props.source.width, height: props.source.height }
const mode = ref<AvatarEditMode>('crop')
const zoom = ref(1)
const offsetX = ref(0)
const offsetY = ref(0)
const rendering = ref(false)
const localError = ref('')

const busy = computed(() => Boolean(props.uploading) || rendering.value)
const errorText = computed(() => localError.value || props.error || '')
const cropView = computed<CropView>(() => ({ zoom: zoom.value, offsetX: offsetX.value, offsetY: offsetY.value }))
const zoomPercent = computed(() => Math.round(zoom.value * 100))
const cropIsDefault = computed(
  () =>
    Math.abs(zoom.value - 1) < 0.0001 &&
    Math.abs(offsetX.value) < 0.0001 &&
    Math.abs(offsetY.value) < 0.0001,
)
// 与 UserAvatar 一致：AI 固定靛紫，其余按用户名哈希取色；完整显示模式的透明区域与预览圆底都复用该底色。
const tintClass = computed(() => (props.isAi ? 'bg-violet-soft! text-violet!' : avatarTint(props.username)))

const dialogRef = ref<HTMLElement | null>(null)
const stageRef = ref<HTMLDivElement | null>(null)
const stageCanvas = ref<HTMLCanvasElement | null>(null)
const previewLarge = ref<HTMLCanvasElement | null>(null)
const previewMedium = ref<HTMLCanvasElement | null>(null)
const previewSmall = ref<HTMLCanvasElement | null>(null)

// ---------- 画布绘制 ----------
let frameId = 0

function renderCanvas(canvas: HTMLCanvasElement | null, boxSize: number): void {
  if (!canvas) return
  if (canvas.width !== boxSize || canvas.height !== boxSize) {
    canvas.width = boxSize
    canvas.height = boxSize
  }
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  drawAvatar(ctx, props.source.canvas, imageSize, {
    mode: mode.value,
    view: cropView.value,
    boxSize,
  })
}

function drawAll(): void {
  renderCanvas(stageCanvas.value, STAGE_PIXELS)
  renderCanvas(previewLarge.value, PREVIEW_LARGE_PIXELS)
  renderCanvas(previewMedium.value, PREVIEW_MEDIUM_PIXELS)
  renderCanvas(previewSmall.value, PREVIEW_SMALL_PIXELS)
}

function scheduleDraw(): void {
  if (frameId) return
  frameId = requestAnimationFrame(() => {
    frameId = 0
    drawAll()
  })
}

watch([mode, zoom, offsetX, offsetY], scheduleDraw)

// ---------- 裁剪视图操作 ----------
function setCropView(view: CropView): void {
  zoom.value = view.zoom
  offsetX.value = view.offsetX
  offsetY.value = view.offsetY
}

function applyZoom(nextZoom: number, anchorX = 0.5, anchorY = 0.5): void {
  setCropView(zoomCropViewAt(imageSize, cropView.value, clampZoom(nextZoom), anchorX, anchorY))
}

function onZoomInput(event: Event): void {
  const value = Number((event.target as HTMLInputElement).value)
  if (Number.isFinite(value)) applyZoom(value)
}

function resetCrop(): void {
  setCropView(defaultCropView())
}

interface StagePoint {
  x: number
  y: number
}

type Gesture =
  | { kind: 'drag'; startView: CropView; startPoint: StagePoint }
  | { kind: 'pinch'; startView: CropView; startDistance: number; startMid: StagePoint }

const pointers = new Map<number, StagePoint>()
let gesture: Gesture | null = null

function stagePointFromClient(clientX: number, clientY: number): StagePoint {
  const rect = stageRef.value?.getBoundingClientRect()
  if (!rect || rect.width <= 0 || rect.height <= 0) return { x: 0.5, y: 0.5 }
  return { x: (clientX - rect.left) / rect.width, y: (clientY - rect.top) / rect.height }
}

function pointerDistance(a: StagePoint, b: StagePoint): number {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

function pointerMidpoint(a: StagePoint, b: StagePoint): StagePoint {
  return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }
}

function startGesture(): void {
  const points = Array.from(pointers.values())
  if (points.length === 0) {
    gesture = null
    return
  }
  if (points.length === 1) {
    gesture = { kind: 'drag', startView: cropView.value, startPoint: points[0] }
    return
  }
  const [first, second] = points
  gesture = {
    kind: 'pinch',
    startView: cropView.value,
    startDistance: Math.max(0.0001, pointerDistance(first, second)),
    startMid: pointerMidpoint(first, second),
  }
}

function onPointerDown(event: PointerEvent): void {
  if (mode.value !== 'crop' || busy.value) return
  if (event.pointerType === 'mouse' && event.button !== 0) return
  const stage = stageRef.value
  if (!stage) return
  event.preventDefault()
  // 阻止默认行为后浏览器不会自动聚焦，这里显式聚焦以便拖动后可直接用方向键与加减键调整。
  stage.focus({ preventScroll: true })
  try {
    stage.setPointerCapture(event.pointerId)
  } catch {
    // 指针已失效时忽略捕获失败
  }
  pointers.set(event.pointerId, stagePointFromClient(event.clientX, event.clientY))
  startGesture()
}

function onPointerMove(event: PointerEvent): void {
  if (!pointers.has(event.pointerId) || !gesture) return
  pointers.set(event.pointerId, stagePointFromClient(event.clientX, event.clientY))
  const points = Array.from(pointers.values())
  if (gesture.kind === 'drag' && points.length === 1) {
    const point = points[0]
    setCropView(
      clampCropView(imageSize, {
        zoom: gesture.startView.zoom,
        offsetX: gesture.startView.offsetX + (point.x - gesture.startPoint.x),
        offsetY: gesture.startView.offsetY + (point.y - gesture.startPoint.y),
      }),
    )
    return
  }
  if (gesture.kind === 'pinch' && points.length >= 2) {
    const [first, second] = points
    const distance = Math.max(0.0001, pointerDistance(first, second))
    const mid = pointerMidpoint(first, second)
    const nextZoom = gesture.startView.zoom * (distance / gesture.startDistance)
    const zoomed = zoomCropViewAt(imageSize, gesture.startView, nextZoom, gesture.startMid.x, gesture.startMid.y)
    setCropView(
      clampCropView(imageSize, {
        zoom: zoomed.zoom,
        offsetX: zoomed.offsetX + (mid.x - gesture.startMid.x),
        offsetY: zoomed.offsetY + (mid.y - gesture.startMid.y),
      }),
    )
  }
}

function endPointer(event: PointerEvent): void {
  if (!pointers.has(event.pointerId)) return
  pointers.delete(event.pointerId)
  try {
    stageRef.value?.releasePointerCapture(event.pointerId)
  } catch {
    // 已释放时忽略
  }
  startGesture()
}

function onWheel(event: WheelEvent): void {
  if (mode.value !== 'crop' || busy.value) return
  event.preventDefault()
  const point = stagePointFromClient(event.clientX, event.clientY)
  const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 100 : 1
  applyZoom(zoom.value * Math.exp(-event.deltaY * unit * 0.0015), point.x, point.y)
}

function onStageKeydown(event: KeyboardEvent): void {
  if (mode.value !== 'crop' || busy.value) return
  if (event.ctrlKey || event.metaKey || event.altKey) return
  const step = event.shiftKey ? 0.08 : 0.02
  let next: CropView | null = null
  switch (event.key) {
    case 'ArrowLeft':
      next = { ...cropView.value, offsetX: offsetX.value - step }
      break
    case 'ArrowRight':
      next = { ...cropView.value, offsetX: offsetX.value + step }
      break
    case 'ArrowUp':
      next = { ...cropView.value, offsetY: offsetY.value - step }
      break
    case 'ArrowDown':
      next = { ...cropView.value, offsetY: offsetY.value + step }
      break
    case '+':
    case '=':
      applyZoom(zoom.value + 0.1)
      event.preventDefault()
      return
    case '-':
    case '_':
      applyZoom(zoom.value - 0.1)
      event.preventDefault()
      return
    default:
      return
  }
  event.preventDefault()
  if (next) setCropView(clampCropView(imageSize, next))
}

// ---------- 弹窗关闭、焦点与提交 ----------
function requestClose(): void {
  if (busy.value) return
  emit('close')
}

function focusableInDialog(): HTMLElement[] {
  const root = dialogRef.value
  if (!root) return []
  const selector = 'button:not([disabled]), input:not([disabled]), [href], [tabindex]:not([tabindex="-1"])'
  return Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(
    (element) => element.offsetParent !== null || element === document.activeElement,
  )
}

function trapTab(event: KeyboardEvent): void {
  const root = dialogRef.value
  if (!root) return
  const items = focusableInDialog()
  if (items.length === 0) {
    event.preventDefault()
    root.focus()
    return
  }
  const first = items[0]
  const last = items[items.length - 1]
  const active = document.activeElement
  if (event.shiftKey) {
    if (active === first || active === root || !root.contains(active)) {
      event.preventDefault()
      last.focus()
    }
    return
  }
  if (active === last || !root.contains(active)) {
    event.preventDefault()
    first.focus()
  }
}

function onDialogKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    requestClose()
    return
  }
  if (event.key === 'Tab') trapTab(event)
}

// 捕获阶段拦截：Esc 始终可关闭；弹窗打开时阻止 App.vue 的全局 /、n、? 快捷键跳到其它页面。
function onWindowKeydownCapture(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    requestClose()
    return
  }
  if (event.ctrlKey || event.metaKey || event.altKey) return
  if (event.key !== '/' && event.key !== 'n' && event.key !== 'N' && event.key !== '?') return
  const target = event.target as HTMLElement | null
  const tag = target?.tagName.toLowerCase()
  if (tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable) return
  event.stopPropagation()
}

async function onSave(): Promise<void> {
  if (busy.value) return
  localError.value = ''
  rendering.value = true
  try {
    const file = await exportAvatarFile(props.source, { mode: mode.value, view: cropView.value })
    emit('save', file)
  } catch (error) {
    localError.value = error instanceof Error && error.message ? error.message : '生成头像图片失败，请重试。'
  } finally {
    rendering.value = false
  }
}

onMounted(() => {
  drawAll()
  window.addEventListener('keydown', onWindowKeydownCapture, true)
  void nextTick(() => dialogRef.value?.focus())
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydownCapture, true)
  if (frameId) cancelAnimationFrame(frameId)
  pointers.clear()
  gesture = null
})
</script>

<template>
  <Teleport to="body">
    <Transition name="tl-scrim" appear>
      <div :class="ui.dialogScrim" @click.self="requestClose">
        <Transition name="tl-dialog" appear>
          <section
            ref="dialogRef"
            tabindex="-1"
            :class="[ui.dialogWide, 'outline-none']"
            role="dialog"
            aria-modal="true"
            aria-labelledby="avatar-editor-title"
            @keydown="onDialogKeydown"
          >
            <header :class="ui.dialogHead">
              <span :class="ui.dialogIcon">
                <AppIcon name="image" :size="20" />
              </span>
              <div class="min-w-0 flex-1">
                <h2 id="avatar-editor-title" :class="ui.dialogTitle">编辑头像</h2>
                <p class="m-0 mt-0.5 text-[13px] text-ink-3">选择要显示的部分，或缩小整张图片。</p>
              </div>
              <button
                type="button"
                class="grid size-8 flex-none place-items-center rounded-[8px] text-ink-3 hover-not-disabled:bg-hover hover-not-disabled:text-ink disabled:cursor-not-allowed disabled:opacity-60"
                aria-label="关闭头像编辑"
                :disabled="busy"
                @click="requestClose"
              >
                <AppIcon name="x" :size="18" />
              </button>
            </header>

            <div class="px-5 pt-4 pb-5">
              <div class="grid gap-4 shell-up:grid-cols-[minmax(0,1fr)_210px] shell-up:items-start">
                <div class="grid gap-2">
                  <div
                    ref="stageRef"
                    :class="[
                      'relative mx-auto aspect-square w-full max-w-[340px] touch-none overflow-hidden rounded-[10px] border border-solid border-border select-none',
                      tintClass,
                      mode === 'crop' ? 'cursor-grab active:cursor-grabbing' : 'cursor-default',
                    ]"
                    role="img"
                    :aria-label="
                      mode === 'crop'
                        ? '头像裁剪区域：拖动或使用方向键移动图片，使用滑块或加减键缩放'
                        : '头像完整显示预览：整张图片等比缩小并居中显示'
                    "
                    tabindex="0"
                    @pointerdown="onPointerDown"
                    @pointermove="onPointerMove"
                    @pointerup="endPointer"
                    @pointercancel="endPointer"
                    @wheel="onWheel"
                    @keydown="onStageKeydown"
                  >
                    <canvas ref="stageCanvas" class="block size-full" aria-hidden="true"></canvas>
                    <div
                      class="pointer-events-none absolute inset-0 rounded-full ring-2 ring-on-media shadow-[0_0_0_9999px_var(--scrim)]"
                      aria-hidden="true"
                    ></div>
                  </div>
                  <p class="m-0 text-center text-[12px] text-ink-3">
                    {{
                      mode === 'crop'
                        ? '圆圈外不显示；拖动选择区域，滚轮、双指或滑块缩放。'
                        : '整张图片等比缩小并居中，四角均在圆内，空白处保持透明。'
                    }}
                  </p>
                </div>

                <aside class="grid content-start gap-3.5">
                  <div class="grid gap-1.5">
                    <p id="avatar-mode-label" class="m-0 text-[12.5px] font-semibold text-ink-2">显示方式</p>
                    <div
                      class="grid grid-cols-2 gap-[2px] rounded-md bg-soft p-[3px]"
                      role="group"
                      aria-labelledby="avatar-mode-label"
                    >
                      <button
                        type="button"
                        :class="[ui.segmentButton, 'text-center', mode === 'crop' ? ui.segmentButtonActive : '']"
                        :aria-pressed="mode === 'crop'"
                        :disabled="busy"
                        @click="mode = 'crop'"
                      >
                        裁剪填充
                      </button>
                      <button
                        type="button"
                        :class="[ui.segmentButton, 'text-center', mode === 'fit' ? ui.segmentButtonActive : '']"
                        :aria-pressed="mode === 'fit'"
                        :disabled="busy"
                        @click="mode = 'fit'"
                      >
                        完整显示
                      </button>
                    </div>
                  </div>

                  <div v-if="mode === 'crop'" class="grid gap-1.5">
                    <div class="flex items-center justify-between gap-2">
                      <label for="avatar-zoom" class="text-[12.5px] font-semibold text-ink-2">
                        缩放 {{ zoomPercent }}%
                      </label>
                      <button
                        type="button"
                        class="rounded-sm px-1.5 py-0.5 text-[12px] font-semibold text-primary hover-not-disabled:bg-primary-soft disabled:cursor-not-allowed disabled:opacity-50"
                        :disabled="busy || cropIsDefault"
                        @click="resetCrop"
                      >
                        重置
                      </button>
                    </div>
                    <input
                      id="avatar-zoom"
                      type="range"
                      min="1"
                      :max="AVATAR_MAX_ZOOM"
                      step="0.01"
                      :value="zoom"
                      :disabled="busy"
                      class="h-1.5 w-full cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-55"
                      @input="onZoomInput"
                    />
                  </div>

                  <div class="grid gap-2">
                    <p class="m-0 text-[12.5px] font-semibold text-ink-2">圆形预览</p>
                    <div class="flex items-end gap-3">
                      <div :class="['size-16 flex-none overflow-hidden rounded-full', tintClass]" aria-hidden="true">
                        <canvas ref="previewLarge" class="block size-full"></canvas>
                      </div>
                      <div :class="['size-10 flex-none overflow-hidden rounded-full', tintClass]" aria-hidden="true">
                        <canvas ref="previewMedium" class="block size-full"></canvas>
                      </div>
                      <div :class="['size-6 flex-none overflow-hidden rounded-full', tintClass]" aria-hidden="true">
                        <canvas ref="previewSmall" class="block size-full"></canvas>
                      </div>
                    </div>
                    <p class="m-0 text-[12px] text-ink-3">按 64 / 40 / 24px 实际尺寸预览。</p>
                  </div>
                </aside>
              </div>

              <div v-if="props.isGif || errorText" class="mt-4 grid gap-2">
                <AlertNote v-if="props.isGif" kind="warning">动图头像将保存为当前显示的一帧静态图片。</AlertNote>
                <AlertNote v-if="errorText" kind="error">{{ errorText }}</AlertNote>
              </div>
            </div>

            <footer :class="[ui.dialogFoot, 'sticky bottom-0']">
              <button
                type="button"
                :class="[ui.button, ui.buttonGhost]"
                :disabled="busy"
                @click="requestClose"
              >
                取消
              </button>
              <button
                type="button"
                :class="[ui.button, ui.buttonPrimary]"
                :disabled="busy"
                @click="onSave"
              >
                <span v-if="busy" :class="[ui.spinner, ui.buttonSpinner]" aria-hidden="true"></span>
                {{ props.uploading ? '上传中…' : rendering ? '生成中…' : '保存头像' }}
              </button>
            </footer>
          </section>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>
