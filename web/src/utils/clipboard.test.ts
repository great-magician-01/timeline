import { describe, expect, it } from 'vitest'
import {
  extractPastedImages,
  hasPlainTextClipboard,
  isPastedImageType,
  pastedImageName,
} from './clipboard'

function imageFile(name = 'image.png', type = 'image/png', bytes = 4): File {
  return new File([new Uint8Array(bytes)], name, { type })
}

interface FakeItem {
  kind: string
  type: string
  file?: File | null
}

function clipboard(input: { items?: FakeItem[]; files?: File[]; text?: string }): DataTransfer {
  const files = input.files ?? []
  return {
    items: (input.items ?? []).map((entry) => ({
      kind: entry.kind,
      type: entry.type,
      getAsFile: () => entry.file ?? null,
    })),
    files,
    getData: (format: string) => (format === 'text/plain' ? input.text ?? '' : ''),
  } as unknown as DataTransfer
}

describe('clipboard image helpers', () => {
  it('extracts a pasted screenshot image', () => {
    const file = imageFile()
    const data = clipboard({ items: [{ kind: 'file', type: 'image/png', file }] })
    const result = extractPastedImages(data)
    expect(result).toHaveLength(1)
    expect(result[0].name).toBe('image.png')
    expect(result[0].type).toBe('image/png')
  })

  it('keeps plain text paste when clipboard carries both text and image', () => {
    const file = imageFile()
    const data = clipboard({
      items: [
        { kind: 'string', type: 'text/plain' },
        { kind: 'file', type: 'image/png', file },
      ],
      files: [file],
      text: 'A1\tB1',
    })
    expect(hasPlainTextClipboard(data)).toBe(true)
    expect(extractPastedImages(data)).toEqual([])
  })

  it('treats plain text equal to the copied image file name as image paste', () => {
    const file = imageFile('photo.png')
    const data = clipboard({
      items: [{ kind: 'file', type: 'image/png', file }],
      files: [file],
      text: 'photo.png',
    })
    expect(hasPlainTextClipboard(data)).toBe(false)
    expect(extractPastedImages(data)).toHaveLength(1)
  })

  it('ignores non-image, svg and empty files while keeping order', () => {
    const first = imageFile('a.png', 'image/png')
    const second = imageFile('b.jpg', 'image/jpeg')
    const data = clipboard({
      items: [
        { kind: 'file', type: 'application/pdf', file: imageFile('doc.pdf', 'application/pdf') },
        { kind: 'file', type: 'image/png', file: first },
        { kind: 'file', type: 'image/svg+xml', file: imageFile('x.svg', 'image/svg+xml') },
        { kind: 'file', type: 'image/png', file: imageFile('empty.png', 'image/png', 0) },
        { kind: 'file', type: 'image/jpeg', file: second },
        { kind: 'file', type: 'image/png', file: null },
      ],
    })
    expect(extractPastedImages(data).map((file) => file.name)).toEqual(['a.png', 'b.jpg'])
  })

  it('falls back to clipboard files when items are unavailable', () => {
    const data = clipboard({ files: [imageFile('photo.webp', 'image/webp'), imageFile('note.txt', 'text/plain')] })
    expect(extractPastedImages(data).map((item) => item.name)).toEqual(['photo.webp'])
  })

  it('names nameless images with timestamp and type extension', () => {
    const now = new Date(2026, 11, 20, 18, 46, 5)
    const data = clipboard({
      items: [
        { kind: 'file', type: 'image/png', file: imageFile('', 'image/png') },
        { kind: 'file', type: 'image/jpeg', file: imageFile('  ', 'image/jpeg') },
      ],
    })
    const result = extractPastedImages(data, now)
    expect(result.map((file) => file.name)).toEqual([
      '粘贴图片-20261220-184605-1.png',
      '粘贴图片-20261220-184605-2.jpg',
    ])
    expect(result[0].type).toBe('image/png')
  })

  it('exposes type and naming helpers and tolerates empty clipboard', () => {
    expect(isPastedImageType('image/webp')).toBe(true)
    expect(isPastedImageType('image/svg+xml')).toBe(false)
    expect(isPastedImageType('application/pdf')).toBe(false)
    expect(pastedImageName(new Date(2026, 0, 2, 3, 4, 5), 3, 'image/unknown')).toBe(
      '粘贴图片-20260102-030405-3.png',
    )
    expect(extractPastedImages(null)).toEqual([])
  })
})
