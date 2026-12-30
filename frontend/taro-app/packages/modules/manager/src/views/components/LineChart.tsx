import { Canvas, View } from '@tarojs/components'
import Taro, { useReady } from '@tarojs/taro'
import { useCallback, useEffect, useMemo, useRef } from 'react'
import type { MetricPoint } from '../../rpc/manager/app/v1/metrics'
import { chartScale } from '../presentation'

export interface LineChartProps {
  points?: MetricPoint[]
  color?: string
  area?: boolean
  lineWidth?: number
  className?: string
}

function rgba(hex: string, alpha: number): string {
  const value = hex.replace('#', '')
  const full =
    value.length === 3
      ? value
          .split('')
          .map((char) => char + char)
          .join('')
      : value
  const num = parseInt(full, 16)
  const r = (num >> 16) & 255
  const g = (num >> 8) & 255
  const b = num & 255
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

function paint(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  data: MetricPoint[],
  color: string,
  area: boolean,
  lineWidth: number,
) {
  if (!data.length) return
  const { max, first, duration } = chartScale(data)
  const points = data.map((sample, index) => {
    const offset = Date.parse(sample.time) - first
    const ratio =
      duration > 0 && Number.isFinite(offset)
        ? offset / duration
        : data.length === 1
          ? 0.5
          : index / (data.length - 1)
    return { x: ratio * width, y: (1 - sample.value / max) * height }
  })
  const trace = () => {
    ctx.beginPath()
    points.forEach((point, index) => {
      if (index === 0) ctx.moveTo(point.x, point.y)
      else ctx.lineTo(point.x, point.y)
    })
  }
  if (area && points.length > 1) {
    trace()
    ctx.lineTo(points[points.length - 1].x, height)
    ctx.lineTo(points[0].x, height)
    ctx.closePath()
    const gradient = ctx.createLinearGradient(0, Math.min(...points.map((p) => p.y)), 0, height)
    gradient.addColorStop(0, rgba(color, 0.22))
    gradient.addColorStop(1, rgba(color, 0.015))
    ctx.fillStyle = gradient
    ctx.fill()
  }
  trace()
  ctx.strokeStyle = color
  ctx.lineWidth = lineWidth
  ctx.lineJoin = 'round'
  ctx.lineCap = 'round'
  ctx.stroke()
}

/** LineChart 基于 canvas 2d 渲染折线与渐变面积。 */
export default function LineChart({
  points = [],
  color = '#1677ff',
  area = true,
  lineWidth = 2,
  className,
}: LineChartProps) {
  const id = useMemo(() => `manager-lc-${Math.random().toString(36).slice(2, 10)}`, [])
  const latest = useRef({ points, color, area, lineWidth })
  latest.current = { points, color, area, lineWidth }
  // Taro H5 的 Canvas 内部节点在宿主元素插入后异步创建，挂载首轮可能取不到，需有限重试
  const h5Retry = useRef(0)

  const resolveAndDraw = useCallback(() => {
    const {
      points: currentPoints,
      color: currentColor,
      area: currentArea,
      lineWidth: currentWidth,
    } = latest.current
    const data = currentPoints
    if (process.env.TARO_ENV === 'h5') {
      const host = document.getElementById(id)
      const canvas =
        host instanceof HTMLCanvasElement ? host : host?.querySelector<HTMLCanvasElement>('canvas')
      if (!canvas) {
        if (h5Retry.current < 30) {
          h5Retry.current += 1
          requestAnimationFrame(resolveAndDraw)
        }
        return
      }
      h5Retry.current = 0
      const rect = canvas.getBoundingClientRect()
      if (!rect.width || !rect.height) return
      const dpr = window.devicePixelRatio || 1
      canvas.width = rect.width * dpr
      canvas.height = rect.height * dpr
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      ctx.scale(dpr, dpr)
      paint(ctx, rect.width, rect.height, data, currentColor, currentArea, currentWidth)
      return
    }

    Taro.createSelectorQuery()
      .select(`#${id}`)
      .fields({ node: true, size: true })
      .exec((result) => {
        const field = (result ?? [])[0] as
          | { node?: HTMLCanvasElement; width?: number; height?: number }
          | undefined
        const canvas = field?.node
        if (canvas && field?.width && field?.height) {
          const dpr = Taro.getSystemInfoSync().pixelRatio || 1
          canvas.width = field.width * dpr
          canvas.height = field.height * dpr
          const ctx = canvas.getContext('2d')
          if (!ctx) return
          ctx.scale(dpr, dpr)
          paint(ctx, field.width, field.height, data, currentColor, currentArea, currentWidth)
          return
        }
      })
  }, [id])

  useReady(() => {
    resolveAndDraw()
  })
  useEffect(() => {
    resolveAndDraw()
  }, [resolveAndDraw, points, color, area, lineWidth])

  return (
    <View className={`manager-linechart ${className ?? ''}`}>
      <Canvas type='2d' id={id} canvasId={id} className='manager-linechart__canvas' />
    </View>
  )
}
