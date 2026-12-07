<script setup lang="ts">
  defineProps<{
    to: string
    title: string
    description?: string
    label?: string
    tone?: number
  }>()
</script>
<template>
  <RouterLink :to="to" class="featured-card" :class="`tone-${(tone ?? 0) % 3}`">
    <div class="featured-card-inner">
      <h3>{{ title }}</h3>
      <p v-if="description">{{ description }}</p>
      <span v-if="label" class="featured-card-label">{{ label }}</span>
    </div>
  </RouterLink>
</template>
