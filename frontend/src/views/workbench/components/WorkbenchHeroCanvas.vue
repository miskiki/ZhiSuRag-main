<template>
  <canvas ref="canvasRef" class="wb-hero-canvas" aria-hidden="true"></canvas>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'

interface FlowPath {
  y: number
  tx: number
  ty: number
  phase: number
}

const canvasRef = ref<HTMLCanvasElement | null>(null)

let raf = 0
let lastFrame = 0
let time = 0
let width = 0
let height = 0
let cx = 0
let cy = 0
let radius = 0
let ctx: CanvasRenderingContext2D | null = null
let baseCtx: CanvasRenderingContext2D | null = null
let buffer: HTMLCanvasElement | null = null
let resizeObserver: ResizeObserver | null = null
let intersectionObserver: IntersectionObserver | null = null
let inViewport = true
let reducedMotion = false
const paths: FlowPath[] = []

const media = typeof window !== 'undefined'
  ? window.matchMedia('(prefers-reduced-motion: reduce)')
  : null

function onMotionPreference() {
  reducedMotion = !!media?.matches
  if (reducedMotion) {
    cancelAnimationFrame(raf)
    raf = 0
    draw(0)
  } else {
    schedule()
  }
}

function schedule() {
  if (raf || reducedMotion || document.hidden || !inViewport) return
  raf = requestAnimationFrame(tick)
}

function tick(timestamp: number) {
  raf = 0
  if (reducedMotion || document.hidden || !inViewport) return
  if (timestamp - lastFrame < 33) {
    raf = requestAnimationFrame(tick)
    return
  }
  lastFrame = timestamp
  time += 1 / 30
  draw(time)
  raf = requestAnimationFrame(tick)
}

function cubic(a: number, b: number, c: number, d: number, p: number): number {
  const q = 1 - p
  return q * q * q * a + 3 * q * q * p * b + 3 * q * p * p * c + p * p * p * d
}

function resize() {
  const canvas = canvasRef.value
  if (!canvas) return
  const rect = canvas.getBoundingClientRect()
  width = rect.width
  height = rect.height
  if (!width || !height) return
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = buffer!.width = Math.round(width * dpr)
  canvas.height = buffer!.height = Math.round(height * dpr)
  ctx = canvas.getContext('2d')
  if (!ctx || !baseCtx) return
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  baseCtx.setTransform(dpr, 0, 0, dpr, 0, 0)
  build()
  draw(reducedMotion ? 0 : time)
}

function build() {
  if (!baseCtx || !width || !height) return
  cx = width * 0.79
  cy = height * 0.49
  radius = Math.min(height * 0.38, width * 0.24)
  paths.length = 0

  for (let index = 0; index < 27; index += 1) {
    const y = height * (0.08 + index / 29)
    const angle = -1.3 + (index / 26) * 2.6
    paths.push({
      y,
      tx: cx + Math.cos(angle) * radius,
      ty: cy + Math.sin(angle) * radius,
      phase: (index * 0.076) % 1,
    })
  }

  baseCtx.clearRect(0, 0, width, height)
  const glow = baseCtx.createRadialGradient(cx, cy, 5, cx, cy, width * 0.45)
  glow.addColorStop(0, '#548e5b45')
  glow.addColorStop(1, '#0e3c2900')
  baseCtx.fillStyle = glow
  baseCtx.fillRect(0, 0, width, height)

  for (const path of paths) {
    baseCtx.beginPath()
    baseCtx.moveTo(width + 20, path.y)
    baseCtx.bezierCurveTo(width * 0.9, path.y, cx + radius + 60, path.ty, path.tx, path.ty)
    baseCtx.strokeStyle = '#87bd9120'
    baseCtx.lineWidth = 0.65
    baseCtx.stroke()
  }

  const rings: Array<[number, string]> = [
    [1, '#b9d1aa48'],
    [1.12, '#8eb89226'],
    [0.9, '#b2d4a01c'],
  ]
  for (const [scale, color] of rings) {
    baseCtx.beginPath()
    baseCtx.ellipse(cx, cy, radius * scale, radius * scale, 0, 0, Math.PI * 2)
    baseCtx.strokeStyle = color
    baseCtx.lineWidth = 0.8
    baseCtx.stroke()
  }
}

function draw(t: number) {
  if (!ctx || !baseCtx || !buffer || !width || !height) return
  ctx.clearRect(0, 0, width, height)
  ctx.drawImage(buffer, 0, 0, width, height)

  for (const path of paths) {
    const p = (t * 0.09 + path.phase) % 1
    const q = 1 - p
    const x = q * q * q * (width + 20)
      + 3 * q * q * p * (width * 0.9)
      + 3 * q * p * p * (cx + radius + 60)
      + p * p * p * path.tx
    const y = q * q * q * path.y
      + 3 * q * q * p * path.y
      + 3 * q * p * p * path.ty
      + p * p * p * path.ty
    ctx.beginPath()
    ctx.arc(x, y, 1.1, 0, Math.PI * 2)
    ctx.fillStyle = '#a9d3a77d'
    ctx.fill()
  }

  for (let index = 0; index < 3; index += 1) {
    const angle = t * 0.27 + (index * Math.PI * 2) / 3
    ctx.beginPath()
    ctx.arc(cx, cy, radius, angle, angle + 0.24)
    ctx.strokeStyle = '#c1dfae8a'
    ctx.lineWidth = 1.5
    ctx.stroke()

    ctx.beginPath()
    ctx.arc(cx + Math.cos(angle) * radius, cy + Math.sin(angle) * radius, 2, 0, Math.PI * 2)
    ctx.fillStyle = '#c5e2b1'
    ctx.fill()
  }

  ctx.font = '500 10px "Segoe UI", sans-serif'
  ctx.fillStyle = '#8eb99d60'
  ctx.textAlign = 'center'
  ctx.fillText('Z H I S H U', cx, cy + 3)
}

function onVisibilityChange() {
  if (document.hidden) {
    cancelAnimationFrame(raf)
    raf = 0
  } else {
    schedule()
  }
}

onMounted(() => {
  const canvas = canvasRef.value
  if (!canvas) return
  buffer = document.createElement('canvas')
  baseCtx = buffer.getContext('2d')
  ctx = canvas.getContext('2d')
  reducedMotion = !!media?.matches
  media?.addEventListener('change', onMotionPreference)
  document.addEventListener('visibilitychange', onVisibilityChange)

  resizeObserver = new ResizeObserver(() => {
    cancelAnimationFrame(raf)
    raf = 0
    resize()
    schedule()
  })
  resizeObserver.observe(canvas)

  intersectionObserver = new IntersectionObserver((entries) => {
    inViewport = entries.some((entry) => entry.isIntersecting)
    if (inViewport) schedule()
    else {
      cancelAnimationFrame(raf)
      raf = 0
    }
  })
  intersectionObserver.observe(canvas)

  resize()
  if (reducedMotion) draw(0)
  else schedule()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
  raf = 0
  media?.removeEventListener('change', onMotionPreference)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  resizeObserver?.disconnect()
  intersectionObserver?.disconnect()
})
</script>
