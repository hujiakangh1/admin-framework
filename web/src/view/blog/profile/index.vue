<template>
  <div class="gva-form-box">
    <el-card v-loading="loading" header="站点资料">
      <ProfileForm :profile="profile" :save-profile="save" @saved="load" />
    </el-card>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getAdminSiteProfile, saveAdminSiteProfile } from '@/api/blog/admin'
  import type { AdminSiteProfile, SaveSiteProfilePayload } from '@/types/blog'
  import ProfileForm from '../components/ProfileForm.vue'

  defineOptions({ name: 'BlogProfile' })

  const loading = ref(false)
  const profile = ref<AdminSiteProfile>()

  const load = async () => {
    loading.value = true
    try {
      const response = await getAdminSiteProfile()
      if (response.code === 0) {
        profile.value = response.data
      }
    } finally {
      loading.value = false
    }
  }

  const save = async (payload: SaveSiteProfilePayload): Promise<boolean> => {
    const response = await saveAdminSiteProfile(payload)
    return response.code === 0
  }

  onMounted(load)
</script>
