<script setup lang="ts">
  import type { PublicCaseSummary } from '@/types/blog'
  defineProps<{ item: PublicCaseSummary }>()
</script>
<template>
  <article class="post-row">
    <RouterLink :to="`/cases/${item.slug}`">
      <div class="post-row-heading">
        <h3>{{ item.title }}</h3>
        <span v-if="item.scenario" class="post-row-tag">{{
          item.scenario
        }}</span>
      </div>
      <p class="post-row-summary">{{ item.resultSummary }}</p>
    </RouterLink>
  </article>
</template>
