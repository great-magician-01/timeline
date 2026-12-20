// 头像编辑几何：裁剪填充始终覆盖编辑区，完整显示按对角线缩进圆形，缩放锚点保持画面位置不变
import { describe, expect, it } from 'vitest'
import {
  AVATAR_MAX_ZOOM,
  AVATAR_OUTPUT_SIZE,
  clampCropView,
  clampZoom,
  cropDrawRect,
  defaultCropView,
  fitDrawRect,
  zoomCropViewAt,
} from './avatarImage'

function cornerDistances(rect: { x: number; y: number; width: number; height: number }, boxSize: number): number[] {
  const center = boxSize / 2
  return [
    [rect.x, rect.y],
    [rect.x + rect.width, rect.y],
    [rect.x, rect.y + rect.height],
    [rect.x + rect.width, rect.y + rect.height],
  ].map(([x, y]) => Math.hypot(x - center, y - center))
}

describe('头像裁剪视图约束', () => {
  it('默认视图为 100% 居中', () => {
    expect(defaultCropView()).toEqual({ zoom: 1, offsetX: 0, offsetY: 0 })
  })

  it('缩放限制在 1 到最大倍率，非法值回退 100%', () => {
    expect(clampZoom(0.2)).toBe(1)
    expect(clampZoom(1.8)).toBe(1.8)
    expect(clampZoom(99)).toBe(AVATAR_MAX_ZOOM)
    expect(clampZoom(Number.NaN)).toBe(1)
  })

  it('缩放为 1 时横图只能左右平移、竖图只能上下平移', () => {
    const landscape = { width: 1600, height: 900 }
    const maxX = (1600 / 900 - 1) / 2
    const view = clampCropView(landscape, { zoom: 1, offsetX: 5, offsetY: 5 })
    expect(view.offsetX).toBeCloseTo(maxX, 10)
    expect(view.offsetY).toBe(0)

    const portrait = { width: 900, height: 1600 }
    const maxY = (1600 / 900 - 1) / 2
    const vertical = clampCropView(portrait, { zoom: 1, offsetX: -5, offsetY: -5 })
    expect(vertical.offsetX).toBe(0)
    expect(vertical.offsetY).toBeCloseTo(-maxY, 10)
  })

  it('放大后平移边界随图片尺寸扩大', () => {
    const image = { width: 1600, height: 900 }
    const view = clampCropView(image, { zoom: 2, offsetX: 99, offsetY: -99 })
    expect(view.offsetX).toBeCloseTo((1600 / 900) * 2 / 2 - 0.5, 10)
    expect(view.offsetY).toBeCloseTo(-0.5, 10)
  })
})

describe('裁剪填充布局', () => {
  it('任意宽高比在 100% 时都铺满正方形编辑区', () => {
    for (const image of [
      { width: 1000, height: 1000 },
      { width: 1600, height: 900 },
      { width: 900, height: 1600 },
      { width: 3000, height: 1200 },
    ]) {
      const rect = cropDrawRect(image, AVATAR_OUTPUT_SIZE, defaultCropView())
      expect(rect.x).toBeLessThanOrEqual(1e-9)
      expect(rect.y).toBeLessThanOrEqual(1e-9)
      expect(rect.x + rect.width).toBeGreaterThanOrEqual(AVATAR_OUTPUT_SIZE - 1e-9)
      expect(rect.y + rect.height).toBeGreaterThanOrEqual(AVATAR_OUTPUT_SIZE - 1e-9)
      expect(rect.width / rect.height).toBeCloseTo(image.width / image.height, 10)
    }
  })

  it('平移贴边时图片边缘与编辑区边缘对齐', () => {
    const image = { width: 1600, height: 900 }
    const maxX = (1600 / 900 - 1) / 2
    const right = cropDrawRect(image, 512, { zoom: 1, offsetX: maxX, offsetY: 0 })
    expect(right.x).toBeCloseTo(0, 9)
    const left = cropDrawRect(image, 512, { zoom: 1, offsetX: -maxX, offsetY: 0 })
    expect(left.x + left.width).toBeCloseTo(512, 9)
  })

  it('放大时绘制尺寸按倍率增长且保持居中', () => {
    const image = { width: 1000, height: 1000 }
    const rect = cropDrawRect(image, 512, { zoom: 2, offsetX: 0, offsetY: 0 })
    expect(rect.x).toBeCloseTo(-256, 9)
    expect(rect.y).toBeCloseTo(-256, 9)
    expect(rect.width).toBeCloseTo(1024, 9)
    expect(rect.height).toBeCloseTo(1024, 9)
  })
})

describe('缩放锚点', () => {
  it('中心缩放保持编辑区中心对应的画面位置不变', () => {
    const image = { width: 1600, height: 900 }
    const view = { zoom: 1.4, offsetX: 0.2, offsetY: -0.1 }
    const next = zoomCropViewAt(image, view, 2, 0.5, 0.5)
    expect(next.zoom).toBe(2)
    expect(next.offsetX / next.zoom).toBeCloseTo(view.offsetX / view.zoom, 10)
    expect(next.offsetY / next.zoom).toBeCloseTo(view.offsetY / view.zoom, 10)
  })

  it('以指定锚点缩放后锚点下的画面位置保持不变', () => {
    const image = { width: 1600, height: 900 }
    const view = { zoom: 1.5, offsetX: 0.05, offsetY: 0 }
    const anchorX = 0.7
    const anchorY = 0.3
    const next = zoomCropViewAt(image, view, 2.2, anchorX, anchorY)
    const beforeX = (anchorX - 0.5 - view.offsetX) / view.zoom
    const beforeY = (anchorY - 0.5 - view.offsetY) / view.zoom
    const afterX = (anchorX - 0.5 - next.offsetX) / next.zoom
    const afterY = (anchorY - 0.5 - next.offsetY) / next.zoom
    expect(afterX).toBeCloseTo(beforeX, 10)
    expect(afterY).toBeCloseTo(beforeY, 10)
  })

  it('超出范围的缩放倍率被钳制并保持覆盖约束', () => {
    const image = { width: 1000, height: 500 }
    const zoomedIn = zoomCropViewAt(image, defaultCropView(), 10, 0.9, 0.1)
    expect(zoomedIn.zoom).toBe(AVATAR_MAX_ZOOM)
    const rect = cropDrawRect(image, 512, zoomedIn)
    expect(rect.x).toBeLessThanOrEqual(1e-9)
    expect(rect.x + rect.width).toBeGreaterThanOrEqual(512 - 1e-9)
    expect(rect.y).toBeLessThanOrEqual(1e-9)
    expect(rect.y + rect.height).toBeGreaterThanOrEqual(512 - 1e-9)

    const zoomedOut = zoomCropViewAt(image, { zoom: 2, offsetX: 0.3, offsetY: 0.2 }, 0.4, 0.5, 0.5)
    expect(zoomedOut.zoom).toBe(1)
    expect(zoomedOut.offsetY).toBe(0)
  })
})

describe('完整显示布局', () => {
  it('方图缩到对角线等于圆直径（约 70.7%）并居中', () => {
    const rect = fitDrawRect({ width: 1000, height: 1000 }, 512)
    expect(rect.width).toBeCloseTo(512 / Math.SQRT2, 9)
    expect(rect.height).toBeCloseTo(512 / Math.SQRT2, 9)
    expect(rect.x).toBeCloseTo(rect.y, 9)
    expect(Math.hypot(rect.width, rect.height)).toBeCloseTo(512, 9)
  })

  it('任意宽高比都保持比例、居中且四角落在圆内', () => {
    const boxSize = AVATAR_OUTPUT_SIZE
    for (const image of [
      { width: 1200, height: 800 },
      { width: 1920, height: 1080 },
      { width: 600, height: 1800 },
      { width: 3000, height: 1000 },
    ]) {
      const rect = fitDrawRect(image, boxSize)
      expect(rect.width).toBeGreaterThan(0)
      expect(rect.height).toBeGreaterThan(0)
      expect(rect.width / rect.height).toBeCloseTo(image.width / image.height, 10)
      expect(rect.x).toBeGreaterThanOrEqual(0)
      expect(rect.y).toBeGreaterThanOrEqual(0)
      expect(rect.x + rect.width).toBeLessThanOrEqual(boxSize + 1e-9)
      expect(rect.y + rect.height).toBeLessThanOrEqual(boxSize + 1e-9)
      expect(rect.x + rect.width / 2).toBeCloseTo(boxSize / 2, 9)
      expect(rect.y + rect.height / 2).toBeCloseTo(boxSize / 2, 9)
      expect(Math.hypot(rect.width, rect.height)).toBeCloseTo(boxSize, 9)
      for (const distance of cornerDistances(rect, boxSize)) {
        expect(distance).toBeLessThanOrEqual(boxSize / 2 + 1e-9)
      }
    }
  })

  it('非法尺寸与非正边长返回空矩形', () => {
    expect(fitDrawRect({ width: 0, height: 100 }, 512)).toEqual({ x: 0, y: 0, width: 0, height: 0 })
    expect(fitDrawRect({ width: 100, height: 100 }, 0)).toEqual({ x: 0, y: 0, width: 0, height: 0 })
    expect(cropDrawRect({ width: -1, height: 100 }, 512, defaultCropView())).toEqual({ x: 0, y: 0, width: 0, height: 0 })
  })
})
