<script setup lang="ts">
  defineProps<{
    state: 'loading' | 'empty' | 'error'
    title: string
    description: string
  }>()
  defineEmits<{ retry: [] }>()
</script>
<template>
  <div
    class="public-state"
    :role="state === 'error' ? 'alert' : 'status'"
    aria-live="polite"
  >
    <span class="state-mark" aria-hidden="true">{{
      state === 'loading' ? '◌' : state === 'error' ? '↻' : '—'
    }}</span>
    <h3>{{ title }}</h3>
    <p>{{ description }}</p>
    <button
      v-if="state === 'error'"
      class="public-button secondary"
      @click="$emit('retry')"
    >
      重新加载
    </button>
  </div>
</template>
