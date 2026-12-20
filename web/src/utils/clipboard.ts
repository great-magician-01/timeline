// 剪贴板图片解析：从粘贴事件的 clipboardData 中提取可直接上传的图片文件。
// 仅当剪贴板没有纯文本时按“粘贴图片”处理：Excel/Word/网页复制的富内容常同时带文本与图片快照，
// 此时保留原有纯文本粘贴，避免把复制来的表格或文字误当图片上传。
// 上传复用既有附件接口与校验，前端只做剪贴板文件筛选与无文件名补名。

const IMAGE_EXTENSIONS: Record<string, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/gif': 'gif',
  'image/webp': 'webp',
  'image/bmp': 'bmp',
  'image/tiff': 'tiff',
  'image/avif': 'avif',
  'image/x-icon': 'ico',
  'image/vnd.microsoft.icon': 'ico',
}

function normalizedType(type: string): string {
  return type.trim().toLowerCase()
}

/** 是否为可粘贴上传的图片类型；SVG 可携带脚本且后端会拒绝，这里提前过滤 */
export function isPastedImageType(type: string): boolean {
  const normalized = normalizedType(type)
  return normalized.startsWith('image/') && normalized !== 'image/svg+xml'
}

/** 剪贴板是否带有需要按文本粘贴处理的纯文本；复制文件时浏览器附带的同名文本不算 */
export function hasPlainTextClipboard(clipboardData: DataTransfer | null | undefined): boolean {
  if (!clipboardData) return false
  let text = ''
  try {
    text = (clipboardData.getData('text/plain') ?? '').trim()
  } catch {
    return false
  }
  if (text === '') return false
  const files = clipboardData.files
  if (files && files.length > 0) {
    for (let i = 0; i < files.length; i += 1) {
      if (files[i]?.name === text) return false
    }
  }
  return true
}

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

/** 无文件名图片（部分环境截图粘贴）的展示文件名，如 粘贴图片-20261220-184600-1.png */
export function pastedImageName(now: Date, index: number, type: string): string {
  const stamp =
    `${now.getFullYear()}${pad2(now.getMonth() + 1)}${pad2(now.getDate())}` +
    `-${pad2(now.getHours())}${pad2(now.getMinutes())}${pad2(now.getSeconds())}`
  const extension = IMAGE_EXTENSIONS[normalizedType(type)] ?? 'png'
  return `粘贴图片-${stamp}-${index}.${extension}`
}

function withFallbackName(file: File, index: number, now: Date): File {
  if (file.name.trim() !== '') return file
  const name = pastedImageName(now, index, file.type)
  try {
    return new File([file], name, { type: file.type, lastModified: file.lastModified })
  } catch {
    // 极旧环境不支持 File 构造器时交给后端兜底命名为“未命名文件”
    return file
  }
}

/**
 * 从粘贴事件提取图片文件：
 * - 剪贴板含纯文本时返回空数组，由调用方继续原有文本粘贴；
 * - 优先读取 items 中的文件项，缺失时回退到 files；
 * - 过滤非图片、SVG 与 0 字节占位文件，并为无文件名图片生成带时间的文件名。
 */
export function extractPastedImages(
  clipboardData: DataTransfer | null | undefined,
  now: Date = new Date(),
): File[] {
  if (!clipboardData || hasPlainTextClipboard(clipboardData)) return []
  const picked: File[] = []
  const items = clipboardData.items
  if (items && items.length > 0) {
    for (let i = 0; i < items.length; i += 1) {
      const item = items[i]
      if (!item || item.kind !== 'file' || !isPastedImageType(item.type)) continue
      const file = item.getAsFile()
      if (file && file.size > 0) picked.push(file)
    }
  }
  if (picked.length === 0) {
    const files = clipboardData.files
    if (files) {
      for (let i = 0; i < files.length; i += 1) {
        const file = files[i]
        if (file && isPastedImageType(file.type) && file.size > 0) picked.push(file)
      }
    }
  }
  return picked.map((file, index) => withFallbackName(file, index + 1, now))
}
