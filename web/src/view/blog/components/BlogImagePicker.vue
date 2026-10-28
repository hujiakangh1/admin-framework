<script setup lang="ts">
  import SelectImage from '@/components/selectImage/selectImage.vue'
  const model = defineModel<string>({ default: '' })
  const choose = (value: string | string[]) => {
    model.value = typeof value === 'string' ? value : ''
  }
</script>
<template>
  <div class="blog-image-picker">
    <SelectImage
      :model-value="model"
      file-type="image"
      @update:model-value="choose"
    /><el-button v-if="model" link type="danger" @click="model = ''"
      >移除图片</el-button
    ><small>从媒体库选择 JPG、PNG、GIF、WebP 或 AVIF 图片。</small>
  </div>
</template>
