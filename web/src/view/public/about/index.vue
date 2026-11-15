<script setup lang="ts">
  import { onMounted } from 'vue'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  const { profile, loading, error, load } = usePublicProfile()
  onMounted(() => load())
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">ABOUT / COLLABORATION</p>
      <h1>关于我</h1>
      <p>在业务与技术之间，寻找可落地的解法。</p>
    </div>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载个人资料"
      description="请稍候。"
    /><ContentState
      v-else-if="error"
      state="error"
      title="个人资料暂时无法加载"
      description="请稍后重试。"
      @retry="load(true)"
    /><template v-else-if="profile"
      ><section
        v-for="section in [
          { title: '个人经历', text: profile.biography },
          { title: '专业方向', text: profile.professionalFocus },
          { title: '协作方式', text: profile.collaborationApproach }
        ]"
        :key="section.title"
        class="about-section"
      >
        <h2>{{ section.title }}</h2>
        <p class="preserve-lines">{{ section.text || '资料正在整理中。' }}</p>
      </section>
      <section v-if="profile.certifications?.length" class="about-section">
        <h2>专业认证</h2>
        <RouterLink to="/certifications" class="text-link"
          >查看全部认证 ↗</RouterLink
        >
      </section>
      <ContactPanel :channels="profile.contactChannels"
    /></template>
  </section>
</template>
