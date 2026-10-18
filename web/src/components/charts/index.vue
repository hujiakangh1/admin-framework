<template>
  <VCharts
    v-if="renderChart"
    :option="options"
    :autoresize="autoResize"
    :style="{ width, height }"
  />
</template>

<script setup lang="ts">
  import { ref, nextTick } from 'vue'
  import VCharts from 'vue-echarts'
  import type { EChartsOption } from 'echarts'
  import { useWindowResize } from '@/hooks/use-windows-resize'

  withDefaults(defineProps<{
    options?: EChartsOption
    autoResize?: boolean
    width?: string
    height?: string
  }>(), {
    options: () => ({}),
    autoResize: true,
    width: '100%',
    height: '100%'
  })
  const renderChart = ref(false)
  nextTick(() => {
    renderChart.value = true
  })
  useWindowResize(() => {
    renderChart.value = false
    nextTick(() => {
      renderChart.value = true
    })
  })
</script>

<style scoped lang="less"></style>
