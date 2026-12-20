// 头像编辑几何与导出：纯计算与浏览器画布处理集中在此，组件只负责交互与渲染。
// 坐标约定：正方形编辑区边长为 1，中心为 (0.5, 0.5)；偏移为图片中心相对编辑区中心的比例。

export const AVATAR_OUTPUT_SIZE = 512
export const AVATAR_MAX_ZOOM = 3
// 解码后源图最长边上限：显示最多约 720px，导出 512px，2560 足够保留最大缩放时的细节并控制内存。
export const AVATAR_SOURCE_MAX_EDGE = 2560

export type AvatarEditMode = 'crop' | 'fit'

export interface ImageSize {
  width: number
  height: number
}

export interface CropView {
  zoom: number
  offsetX: number
  offsetY: number
}

export interface DrawRect {
  x: number
  y: number
  width: number
  height: number
}

export interface AvatarSource {
  canvas: HTMLCanvasElement
  width: number
  height: number
}

export interface AvatarDrawOptions {
  mode: AvatarEditMode
  view: CropView
  boxSize?: number
}

export function defaultCropView(): CropView {
  return { zoom: 1, offsetX: 0, offsetY: 0 }
}

export function clampZoom(zoom: number): number {
  if (!Number.isFinite(zoom)) return 1
  return Math.min(AVATAR_MAX_ZOOM, Math.max(1, zoom))
}

function clampOffset(value: number, limit: number): number {
  const safe = Number.isFinite(value) ? value : 0
  const clamped = Math.min(limit, Math.max(-limit, safe))
  return clamped === 0 ? 0 : clamped
}

function validSize(image: ImageSize): boolean {
  return Number.isFinite(image.width) && Number.isFinite(image.height) && image.width > 0 && image.height > 0
}

/** 把裁剪视图限制在合法范围：缩放最小为 1（铺满正方形），平移后图片始终覆盖编辑区。 */
export function clampCropView(image: ImageSize, view: CropView): CropView {
  const zoom = clampZoom(view.zoom)
  if (!validSize(image)) return { zoom, offsetX: 0, offsetY: 0 }
  const minEdge = Math.min(image.width, image.height)
  const displayedWidth = (image.width / minEdge) * zoom
  const displayedHeight = (image.height / minEdge) * zoom
  const maxX = Math.max(0, (displayedWidth - 1) / 2)
  const maxY = Math.max(0, (displayedHeight - 1) / 2)
  return {
    zoom,
    offsetX: clampOffset(view.offsetX, maxX),
    offsetY: clampOffset(view.offsetY, maxY),
  }
}

/** 以编辑区内归一化坐标 (anchorX, anchorY) 为锚点缩放：锚点下的画面位置保持不动。 */
export function zoomCropViewAt(
  image: ImageSize,
  view: CropView,
  nextZoom: number,
  anchorX: number,
  anchorY: number,
): CropView {
  const current = clampCropView(image, view)
  const zoom = clampZoom(nextZoom)
  const ratio = zoom / current.zoom
  const anchor = {
    x: Number.isFinite(anchorX) ? anchorX : 0.5,
    y: Number.isFinite(anchorY) ? anchorY : 0.5,
  }
  const relX = anchor.x - 0.5 - current.offsetX
  const relY = anchor.y - 0.5 - current.offsetY
  return clampCropView(image, {
    zoom,
    offsetX: anchor.x - 0.5 - relX * ratio,
    offsetY: anchor.y - 0.5 - relY * ratio,
  })
}

/** 裁剪填充：按 cover 铺满编辑区，再应用缩放与平移。 */
export function cropDrawRect(image: ImageSize, boxSize: number, view: CropView): DrawRect {
  if (!validSize(image) || boxSize <= 0) return { x: 0, y: 0, width: 0, height: 0 }
  const clamped = clampCropView(image, view)
  const baseScale = boxSize / Math.min(image.width, image.height)
  const scale = baseScale * clamped.zoom
  const width = image.width * scale
  const height = image.height * scale
  const centerX = boxSize / 2 + clamped.offsetX * boxSize
  const centerY = boxSize / 2 + clamped.offsetY * boxSize
  return { x: centerX - width / 2, y: centerY - height / 2, width, height }
}

/** 完整显示：按图片对角线等于圆形直径等比缩小并居中，保证圆形头像裁切后四角也不丢失。 */
export function fitDrawRect(image: ImageSize, boxSize: number): DrawRect {
  if (!validSize(image) || boxSize <= 0) return { x: 0, y: 0, width: 0, height: 0 }
  const diagonal = Math.hypot(image.width, image.height)
  const scale = boxSize / diagonal
  const width = image.width * scale
  const height = image.height * scale
  return { x: (boxSize - width) / 2, y: (boxSize - height) / 2, width, height }
}

/** 把头像画到目标画布：裁剪模式铺满正方形；完整显示模式按圆形内接矩形居中，画布其余区域保持透明。 */
export function drawAvatar(
  ctx: CanvasRenderingContext2D,
  source: CanvasImageSource,
  image: ImageSize,
  options: AvatarDrawOptions,
): void {
  const boxSize = options.boxSize ?? AVATAR_OUTPUT_SIZE
  if (!validSize(image) || boxSize <= 0) return
  ctx.save()
  ctx.clearRect(0, 0, boxSize, boxSize)
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  const rect =
    options.mode === 'fit'
      ? fitDrawRect(image, boxSize)
      : cropDrawRect(image, boxSize, options.view)
  if (rect.width > 0 && rect.height > 0) {
    ctx.drawImage(source, 0, 0, image.width, image.height, rect.x, rect.y, rect.width, rect.height)
  }
  ctx.restore()
}

interface DecodedImage {
  source: CanvasImageSource
  width: number
  height: number
  release: () => void
}

async function decodeWithImageElement(file: Blob): Promise<DecodedImage> {
  const url = URL.createObjectURL(file)
  try {
    const image = new Image()
    image.decoding = 'async'
    await new Promise<void>((resolve, reject) => {
      image.onload = () => resolve()
      image.onerror = () => reject(new Error('图片解码失败'))
      image.src = url
    })
    return {
      source: image,
      width: image.naturalWidth || image.width,
      height: image.naturalHeight || image.height,
      release: () => URL.revokeObjectURL(url),
    }
  } catch (error) {
    URL.revokeObjectURL(url)
    throw error
  }
}

async function decodeImageFile(file: Blob): Promise<DecodedImage> {
  if (typeof createImageBitmap === 'function') {
    try {
      // from-image 按 EXIF 方向解码，避免手机竖拍照片横躺。
      const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
      return {
        source: bitmap,
        width: bitmap.width,
        height: bitmap.height,
        release: () => bitmap.close(),
      }
    } catch {
      // 某些格式或旧浏览器不支持 createImageBitmap，回退到 <img> 解码。
    }
  }
  return decodeWithImageElement(file)
}

/** 解码用户选择的图片并归一化为源画布（应用 EXIF 方向，超大图等比缩到最长边上限）。 */
export async function loadAvatarSource(file: Blob): Promise<AvatarSource> {
  const decoded = await decodeImageFile(file)
  try {
    if (decoded.width <= 0 || decoded.height <= 0) throw new Error('图片尺寸无效')
    const scale = Math.min(1, AVATAR_SOURCE_MAX_EDGE / Math.max(decoded.width, decoded.height))
    const width = Math.max(1, Math.round(decoded.width * scale))
    const height = Math.max(1, Math.round(decoded.height * scale))
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('无法创建画布')
    ctx.imageSmoothingEnabled = true
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(decoded.source, 0, 0, decoded.width, decoded.height, 0, 0, width, height)
    return { canvas, width, height }
  } finally {
    decoded.release()
  }
}

function canvasToBlob(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null> {
  return new Promise((resolve) => {
    try {
      canvas.toBlob((blob) => resolve(blob), type, quality)
    } catch {
      resolve(null)
    }
  })
}

/** 导出 512×512 头像文件：优先带透明通道的 WebP，浏览器不支持时回退 PNG，并按实际 MIME 命名。 */
export async function exportAvatarFile(
  source: AvatarSource,
  options: { mode: AvatarEditMode; view: CropView },
): Promise<File> {
  const size = AVATAR_OUTPUT_SIZE
  const canvas = document.createElement('canvas')
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('无法创建画布')
  drawAvatar(ctx, source.canvas, { width: source.width, height: source.height }, {
    mode: options.mode,
    view: options.view,
    boxSize: size,
  })
  let blob = await canvasToBlob(canvas, 'image/webp', 0.9)
  if (!blob || blob.type !== 'image/webp' || blob.size === 0) {
    blob = await canvasToBlob(canvas, 'image/png')
  }
  if (!blob || blob.size === 0) throw new Error('生成头像图片失败，请重试。')
  const isWebp = blob.type === 'image/webp'
  const type = isWebp ? 'image/webp' : 'image/png'
  const extension = isWebp ? 'webp' : 'png'
  return new File([blob], `avatar.${extension}`, { type })
}
