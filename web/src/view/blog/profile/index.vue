<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getAdminSiteProfile } from '@/api/blog/admin'
  import type { AdminSiteProfile } from '@/types/blog'
  import ProfileForm from '../components/ProfileForm.vue'
  import '@/style/blog-admin.scss'
  import '@/style/public.scss'
  defineOptions({ name: 'BlogProfile' })
  const profile = ref<AdminSiteProfile>()
  const loading = ref(false)
  const error = ref(false)
  async function load() {
    loading.value = true
    error.value = false
    try {
      const response = await getAdminSiteProfile()
      if (response.code !== 0) throw new Error()
      profile.value = response.data
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }
  onMounted(load)
</script>
<template>
  <div class="blog-admin">
    <div class="blog-admin-heading">
      <div>
        <h1>站点资料</h1>
        <p>维护个人介绍、首页内容、认证资质和明确授权公开的联系渠道。</p>
      </div>
      <a href="/about" target="_blank" rel="noopener noreferrer"
        >查看关于页面 ↗</a
      >
    </div>
    <div v-loading="loading" class="gva-table-box">
      <el-result v-if="error" icon="error" title="站点资料加载失败"
        ><template #extra
          ><el-button type="primary" @click="load"
            >重新加载</el-button
          ></template
        ></el-result
      ><ProfileForm
        v-else-if="profile"
        :profile="profile"
        @saved="profile = $event"
      />
    </div>
  </div>
</template>
