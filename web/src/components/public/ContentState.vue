<template>
  <section class="public-content-state" :class="`is-${props.state}`" role="status" aria-live="polite">
    <div class="public-content-state__marker" aria-hidden="true"></div>
    <div>
      <h2>{{ props.title }}</h2>
      <p>{{ props.description }}</p>
      <button v-if="props.state === 'error'" class="public-button public-button--secondary" type="button" @click="emit('retry')">
        重新加载
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
  const props = defineProps<{
    state: 'loading' | 'empty' | 'error'
    title: string
    description: string
  }>()

  const emit = defineEmits<{ retry: [] }>()
</script>
