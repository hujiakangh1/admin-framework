<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { getUrl } from '@/utils/image'
  import { safeBlogImage } from '@/utils/blogMarkdown'
  const props = defineProps<{ url: string; label: string }>()
  const failed = ref(false)
  watch(
    () => props.url,
    () => {
      failed.value = false
    }
  )
  const image = computed(() => safeBlogImage(getUrl(props.url) || ''))
</script>
<template>
  <div class="content-cover">
    <img
      v-if="image && !failed"
      :src="image"
      :alt="label"
      loading="lazy"
      @error="failed = true"
    />
    <div
      v-else
      class="cover-placeholder"
      role="img"
      :aria-label="`${label}，默认封面`"
    >
      <span>ERP / ENGINEERING</span><strong>{{ label }}</strong
      ><span class="cover-grid" aria-hidden="true">＋ &nbsp; ＋ &nbsp; ＋</span>
    </div>
  </div>
</template>
