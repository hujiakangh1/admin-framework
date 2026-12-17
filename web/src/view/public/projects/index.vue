<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getPublicProjects } from '@/api/blog/public'
  import type { PublicGitHubProject } from '@/types/blog'
  import ContentState from '@/components/public/ContentState.vue'
  import ProjectGallery from '@/components/public/ProjectGallery.vue'
  const projects = ref<PublicGitHubProject[]>([])
  const loading = ref(true)
  const error = ref(false)
  async function load() {
    loading.value = true
    error.value = false
    try {
      const response = await getPublicProjects({ page: 1, pageSize: 100 })
      if (response.code !== 0) throw new Error()
      projects.value = response.data.list ?? []
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }
  onMounted(load)
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">OPEN SOURCE</p>
      <h1>开源项目</h1>
      <p>公开维护的工具与实践代码。</p>
    </div>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载开源项目"
      description="请稍候。"
    />
    <ContentState
      v-else-if="error"
      state="error"
      title="开源项目暂时无法加载"
      description="请稍后重试。"
      @retry="load"
    />
    <ProjectGallery v-else-if="projects.length" :items="projects" />
    <ContentState
      v-else
      state="empty"
      title="项目整理中"
      description="公开的开源项目将在这里展示。"
    />
  </section>
</template>
