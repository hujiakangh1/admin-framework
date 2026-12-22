<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import { safeBlogImage } from '@/utils/blogMarkdown'
  import { getUrl } from '@/utils/image'
  import { parseSkillLines } from '@/utils/skillLines'
  const { profile, loading, error, load } = usePublicProfile()
  const avatar = computed(() =>
    safeBlogImage(getUrl(profile.value?.avatarUrl || '') || '')
  )
  const avatarFailed = ref(false)
  watch(avatar, () => {
    avatarFailed.value = false
  })
  const skills = computed(() =>
    parseSkillLines(profile.value?.professionalFocus || '')
  )
  onMounted(() => load())
</script>
<template>
  <section class="public-page">
    <div class="page-heading about-heading">
      <img
        v-if="avatar && !avatarFailed"
        :src="avatar"
        alt="个人头像"
        width="96"
        height="96"
        @error="avatarFailed = true"
      />
      <div>
        <p class="eyebrow">ABOUT / EXPERIENCE</p>
        <h1>关于我</h1>
        <p v-if="profile?.roleDescription" class="about-role">
          {{ profile.roleDescription }}
        </p>
        <p class="about-intro">经历、技术能力与工作方式。</p>
      </div>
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
      ><section class="about-section">
        <h2>工作经历</h2>
        <p class="preserve-lines">
          {{ profile.biography || '资料正在整理中。' }}
        </p>
      </section>
      <section class="about-section">
        <h2>技术能力</h2>
        <dl v-if="skills.length" class="skill-list">
          <div v-for="(skill, index) in skills" :key="index">
            <dt v-if="skill.name">{{ skill.name }}</dt>
            <dd :class="{ whole: !skill.name }">{{ skill.detail }}</dd>
          </div>
        </dl>
        <p v-else class="preserve-lines">资料正在整理中。</p>
      </section>
      <section class="about-section">
        <h2>工作方式</h2>
        <p class="preserve-lines">
          {{ profile.collaborationApproach || '资料正在整理中。' }}
        </p>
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
