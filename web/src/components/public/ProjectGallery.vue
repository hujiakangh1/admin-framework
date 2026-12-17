<script setup lang="ts">
  import type { PublicGitHubProject } from '@/types/blog'
  import ProjectCard from './ProjectCard.vue'
  defineProps<{ items: readonly PublicGitHubProject[] }>()
</script>
<template>
  <div class="public-card-grid">
    <ProjectCard v-for="item in items" :key="item.url" :item="item" />
  </div>
</template>
