<template>
  <el-carousel class="-mt-2">
    <el-carousel-item
      class="cursor-pointer lg:h-40"
      v-for="(item, index) in banners"
      :key="index"
      @click="openLink(item.link)"
    >
      <el-image class="h-full w-full" :src="item.img" fit="fill"></el-image>
    </el-carousel-item>
  </el-carousel>
</template>

<script setup lang="ts">
  import banner from '@/assets/banner.jpg'
  import banner2 from '@/assets/banner2.jpg'

  const openLink = (link: string) => {
    window.open(link, '_blank')
  }

  const banners: Array<{ img: string; link: string }> = []
</script>

<style scoped lang="scss"></style>
