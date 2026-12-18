<script setup lang="ts">
  import { computed } from 'vue'
  import type { PublicGitHubProject } from '@/types/blog'
  import {
    formatCount,
    formatUpdatedDate,
    platformLabel
  } from '@/utils/githubProjects'
  const props = defineProps<{ item: PublicGitHubProject }>()
  const updated = computed(() => formatUpdatedDate(props.item.pushedAt))
</script>
<template>
  <article class="public-card project-card">
    <div class="card-body">
      <p class="eyebrow">
        <span>{{ item.owner }}</span>
        <span class="project-platform">{{ platformLabel(item.platform) }}</span>
        <span v-if="item.archived" class="project-archived">已归档</span>
      </p>
      <h3>
        <a
          class="project-link"
          :href="item.url"
          target="_blank"
          rel="noopener noreferrer"
          >{{ item.name }}</a
        >
      </h3>
      <p v-if="item.description" class="card-description">
        {{ item.description }}
      </p>
      <ul v-if="item.topics.length" class="project-topics">
        <li v-for="topic in item.topics" :key="topic">{{ topic }}</li>
      </ul>
      <p class="project-meta">
        <span v-if="item.language">{{ item.language }}</span>
        <span :aria-label="`${item.stars} 个 Star`"
          >★ {{ formatCount(item.stars) }}</span
        >
        <span :aria-label="`${item.forks} 个 Fork`"
          >Fork {{ formatCount(item.forks) }}</span
        >
        <span v-if="updated">更新于 {{ updated }}</span>
      </p>
      <a
        v-if="item.homepageUrl"
        class="text-link project-homepage"
        :href="item.homepageUrl"
        target="_blank"
        rel="noopener noreferrer"
        >在线演示 <span aria-hidden="true">↗</span></a
      >
    </div>
  </article>
</template>
