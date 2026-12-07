<template>
  <section
    class="gva-dash-card rounded-xl"
    :class="[customClass || '', withoutPadding ? 'p-0' : 'p-5']"
  >
    <header v-if="title" class="mb-4 flex items-baseline justify-between gap-3">
      <div>
        <h2 class="m-0 text-[15px] font-semibold text-[var(--gva-ink)]">
          {{ title }}
        </h2>
        <p v-if="description" class="m-0 mt-1 text-xs text-[var(--gva-muted)]">
          {{ description }}
        </p>
      </div>
      <slot name="action" />
    </header>
    <slot />
  </section>
</template>

<script setup lang="ts">
  defineProps({
    title: {
      type: String,
      default: ''
    },
    description: {
      type: String,
      default: ''
    },
    customClass: {
      type: String,
      default: ''
    },
    withoutPadding: {
      type: Boolean,
      default: false
    }
  })
</script>

<style scoped lang="scss">
  .gva-dash-card {
    background: var(--gva-surface);
    border: 1px solid var(--gva-line);
    color: var(--gva-ink);
  }
</style>
