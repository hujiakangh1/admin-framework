<template>
  <article class="public-entry-card public-case-card">
    <div class="public-entry-card__media" :class="{ 'has-image': imageUrl }">
      <img
        v-if="showImage"
        :src="imageUrl"
        :alt="`${caseStudy.title}封面`"
        @error="hideImage"
      />
      <span v-if="!showImage" class="public-entry-card__placeholder" aria-label="项目案例">项目案例</span>
    </div>
    <div class="public-entry-card__body">
      <p class="public-entry-card__kicker">{{ caseStudy.scenario }}</p>
      <h2><RouterLink :to="{ name: 'PublicCaseDetail', params: { slug: caseStudy.slug } }">{{ caseStudy.title }}</RouterLink></h2>
      <p>{{ caseStudy.resultSummary }}</p>
      <RouterLink class="public-text-link" :to="{ name: 'PublicCaseDetail', params: { slug: caseStudy.slug } }">查看案例</RouterLink>
    </div>
  </article>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'
  import type { PublicCaseSummary } from '@/types/blog'
  import { resolvePublicMediaUrl } from '@/utils/image'

  const props = defineProps<{ caseStudy: PublicCaseSummary }>()
  const imageUrl = computed(() => resolvePublicMediaUrl(props.caseStudy.coverImageUrl))
  const imageAvailable = ref(Boolean(imageUrl.value))
  const showImage = computed(() => Boolean(imageUrl.value) && imageAvailable.value)
  const hideImage = () => {
    imageAvailable.value = false
  }
</script>
