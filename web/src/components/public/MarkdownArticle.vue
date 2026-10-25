<template>
  <div class="public-markdown" v-html="rendered.html"></div>
</template>

<script setup lang="ts">
  import { computed } from 'vue'
  import { renderBlogMarkdown } from '@/utils/blogMarkdown'

  const props = defineProps<{ markdown: string }>()
  const rendered = computed(() => renderBlogMarkdown(props.markdown ?? ''))
</script>
