<script setup lang="ts">
  import ContentCover from './ContentCover.vue'
  import type { PublicCaseSummary } from '@/types/blog'
  defineProps<{ item: PublicCaseSummary }>()
</script>
<template>
  <article class="public-card">
    <RouterLink :to="`/cases/${item.slug}`"
      ><ContentCover :url="item.coverImageUrl" :label="item.title" />
      <div class="card-body">
        <p class="eyebrow">{{ item.scenario || '项目实践' }}</p>
        <h3>{{ item.title }}</h3>
        <p class="card-description">{{ item.resultSummary }}</p>
        <p v-if="item.myRole" class="case-role">
          <strong>我的角色：</strong>{{ item.myRole }}
        </p>
        <span class="text-link"
          >了解项目 <span aria-hidden="true">↗</span></span
        >
      </div></RouterLink
    >
  </article>
</template>
