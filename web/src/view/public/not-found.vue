<script setup lang="ts">
  import '@/style/public.scss'
  defineProps<{ embedded?: boolean }>()
</script>
<template>
  <div
    :class="embedded ? 'public-not-found' : 'public-portal public-not-found'"
  >
    <p class="eyebrow">404 / PAGE NOT FOUND</p>
    <h1>这一页，暂未写下。</h1>
    <p>内容不存在或暂不可访问，可以从其他地方继续阅读。</p>
    <div class="public-actions">
      <RouterLink class="public-button" to="/">回到首页</RouterLink
      ><RouterLink class="public-button secondary" to="/articles"
        >技术文章</RouterLink
      ><RouterLink class="text-link" to="/cases">项目案例 ↗</RouterLink>
    </div>
  </div>
</template>
