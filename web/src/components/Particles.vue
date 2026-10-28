<template>
  <div class="particles-container">
    <canvas
      ref="canvasRef"
      class="particles-canvas"
      :width="canvasWidth"
      :height="canvasHeight"
    ></canvas>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'

const canvasRef = ref<HTMLCanvasElement | null>(null)
const canvasWidth = ref(1920)
const canvasHeight = ref(1080)

let ctx: CanvasRenderingContext2D | null = null
let animationId: number | null = null
let particles: Particle[] = []

const props = defineProps({
  particleCount: {
    type: Number,
    default: 100
  },
  particleSize: {
    type: Number,
    default: 2
  },
  lineDistance: {
    type: Number,
    default: 120
  },
  lineOpacity: {
    type: Number,
    default: 0.2
  },
  particleColor: {
    type: String,
    default: 'rgba(100, 180, 255, 0.7)'
  },
  lineColor: {
    type: String,
    default: 'rgba(100, 180, 255, 0.15)'
  }
})

class Particle {
  canvas: HTMLCanvasElement
  x!: number
  y!: number
  vx!: number
  vy!: number
  size!: number

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas
    this.reset()
  }

  reset() {
    this.x = Math.random() * this.canvas.width
    this.y = Math.random() * this.canvas.height
    this.vx = (Math.random() - 0.5) * 0.4
    this.vy = (Math.random() - 0.5) * 0.4
    this.size = Math.random() * props.particleSize + 1
  }

  update() {
    this.x += this.vx
    this.y += this.vy

    if (this.x < 0) {
      this.x = this.canvas.width
    } else if (this.x > this.canvas.width) {
      this.x = 0
    }
    if (this.y < 0) {
      this.y = this.canvas.height
    } else if (this.y > this.canvas.height) {
      this.y = 0
    }
  }

  draw(ctx: CanvasRenderingContext2D) {
    ctx.beginPath()
    ctx.arc(this.x, this.y, this.size, 0, Math.PI * 2)
    ctx.fillStyle = props.particleColor
    ctx.fill()
  }
}

const initParticles = () => {
  particles = []
  const canvas = canvasRef.value
  if (!canvas) return
  for (let i = 0; i < props.particleCount; i++) {
    particles.push(new Particle(canvas))
  }
}

const drawLines = (ctx: CanvasRenderingContext2D) => {
  for (let i = 0; i < particles.length; i++) {
    for (let j = i + 1; j < particles.length; j++) {
      const dx = particles[i].x - particles[j].x
      const dy = particles[i].y - particles[j].y
      const distance = Math.sqrt(dx * dx + dy * dy)

      if (distance < props.lineDistance) {
        ctx.beginPath()
        ctx.strokeStyle = props.lineColor
        ctx.lineWidth = (1 - distance / props.lineDistance) * 0.5
        ctx.moveTo(particles[i].x, particles[i].y)
        ctx.lineTo(particles[j].x, particles[j].y)
        ctx.stroke()
      }
    }
  }
}

const animate = () => {
  const canvas = canvasRef.value
  if (!ctx || !canvas) return

  ctx.clearRect(0, 0, canvas.width, canvas.height)

  particles.forEach((particle) => {
    particle.update()
    if (ctx) particle.draw(ctx)
  })

  drawLines(ctx)

  animationId = requestAnimationFrame(animate)
}

const handleResize = () => {
  const container = canvasRef.value?.parentElement
  if (container) {
    const rect = container.getBoundingClientRect()
    canvasWidth.value = rect.width || window.innerWidth
    canvasHeight.value = rect.height || window.innerHeight
    initParticles()
  }
}

onMounted(() => {
  const canvas = canvasRef.value
  if (canvas) {
    ctx = canvas.getContext('2d')
    handleResize()
    setTimeout(() => {
      animate()
    }, 100)
    window.addEventListener('resize', handleResize)
  }
})

onUnmounted(() => {
  if (animationId) {
    cancelAnimationFrame(animationId)
  }
  window.removeEventListener('resize', handleResize)
})
</script>

<style scoped>
.particles-container {
  position: fixed;
  top: 0;
  left: 0;
  width: 100vw;
  height: 100vh;
  pointer-events: none;
  z-index: 0;
  overflow: hidden;
}

.particles-canvas {
  width: 100%;
  height: 100%;
}
</style>