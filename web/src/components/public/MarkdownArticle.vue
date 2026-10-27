<script setup lang="ts">
  import { computed } from 'vue'
  import { renderBlogMarkdown } from '@/utils/blogMarkdown'
  import 'highlight.js/styles/github.css'
  const props = defineProps<{ markdown: string }>()
  const rendered = computed(() => renderBlogMarkdown(props.markdown))
</script>
<template><div class="markdown-article" v-html="rendered.html" /></template>
