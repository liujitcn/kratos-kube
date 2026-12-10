import { Canvas, View } from '@tarojs/components'
import Taro, { useReady } from '@tarojs/taro'
import { useCallback, useEffect, useMemo, useRef } from 'react'
import './monitor.scss'

export interface LineChartPoint {
  period?: string | number
  value?: number | string
}

export interface LineChartProps {
  points?: LineChartPoint[]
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
  data: number[],
  color: string,
  area: boolean,
  lineWidth: number,
) {
  if (!data.length) return
  const pad = 10
  const max = Math.max(...data, 1)
  const points = data.map((value, index) => ({
    x: data.length === 1 ? width / 2 : pad + (index * (width - pad * 2)) / (data.length - 1),
    y: pad + (1 - value / max) * (height - pad * 2),
  }))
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
    const gradient = ctx.createLinearGradient(0, 0, 0, height)
    gradient.addColorStop(0, rgba(color, 0.35))
    gradient.addColorStop(1, rgba(color, 0))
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
    const { points: currentPoints, color: currentColor, area: currentArea, lineWidth: currentWidth } =
      latest.current
    const data = currentPoints.map((item) => Number(item.value) || 0)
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
