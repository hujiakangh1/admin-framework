<script setup lang="ts">
  import { onMounted } from 'vue'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import CertificationGallery from '@/components/public/CertificationGallery.vue'
  import ContentState from '@/components/public/ContentState.vue'
  const { profile, loading, error, load } = usePublicProfile()
  onMounted(() => load())
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">PROFESSIONAL CERTIFICATIONS</p>
      <h1>认证资质</h1>
      <p>以持续学习，积累业务与技术能力。</p>
    </div>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载认证资料"
      description="请稍候。"
    />
    <ContentState
      v-else-if="error"
      state="error"
      title="认证资料暂时无法加载"
      description="请稍后重试。"
      @retry="load(true)"
    />
    <CertificationGallery
      v-else-if="profile?.certifications?.length"
      :items="profile.certifications"
    />
    <ContentState
      v-else
      state="empty"
      title="认证资料正在整理中"
      description="公开的认证资料将在这里展示。"
    />
  </section>
</template>
