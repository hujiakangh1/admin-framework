<template>
  <div class="public-page public-about">
    <ContentState
      v-if="loading || error"
      :state="loading ? 'loading' : 'error'"
      :title="loading ? '正在加载公开资料' : '公开资料暂时不可用'"
      :description="loading ? '正在获取页面所需资料。' : '请稍后再次尝试加载。'"
      @retry="load(true)"
    />
    <template v-else-if="profile">
      <p class="public-section-label">关于</p>
      <h1>{{ profile.brandName }}</h1>
      <p class="public-about__lead">{{ profile.roleDescription }}</p>
      <div class="public-about__sections">
        <section><h2>专业简介</h2><p>{{ profile.biography }}</p></section>
        <section><h2>专业关注</h2><p>{{ profile.professionalFocus }}</p></section>
        <section><h2>协作方式</h2><p>{{ profile.collaborationApproach }}</p></section>
      </div>
      <ContactPanel :channels="profile.contactChannels" />
    </template>
  </div>
</template>

<script setup lang="ts">
  import { onMounted } from 'vue'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import { usePublicProfile } from '@/composables/usePublicProfile'

  const { profile, loading, error, load } = usePublicProfile()
  onMounted(() => { void load() })
</script>
