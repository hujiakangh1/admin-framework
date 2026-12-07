<template>
  <div
    class="gva-header flex justify-between fixed top-0 left-0 right-0 z-10 h-16 bg-white text-slate-700 dark:text-slate-300 dark:bg-slate-900 items-center px-3"
  >
    <div class="flex items-center cursor-pointer flex-1">
      <div
        class="flex items-center gap-2.5 cursor-pointer pl-1"
        :class="isMobile ? '' : 'min-w-48'"
        @click="router.push({ name: 'AdminEntry' })"
      >
        <Logo :size="1.75" />
        <div
          v-if="!isMobile"
          class="inline-flex text-[15px] font-semibold tracking-tight text-slate-900 dark:text-slate-100"
          :class="
            (config.side_mode === 'head' ||
              config.side_mode === 'combination') &&
            'min-w-fit'
          "
        >
          {{ appConfig.appName }}
        </div>
      </div>

      <el-breadcrumb
        v-show="!isMobile"
        v-if="config.side_mode !== 'head' && config.side_mode !== 'combination'"
        class="gva-header-breadcrumb ml-4 pl-4"
      >
        <el-breadcrumb-item
          v-for="item in matched.slice(1, matched.length)"
          :key="item.path"
        >
          {{ fmtTitle(item.meta.title ?? '', route) }}
        </el-breadcrumb-item>
      </el-breadcrumb>
      <gva-aside
        v-if="config.side_mode === 'head' && !isMobile"
        class="flex-1"
      />
      <gva-aside
        v-if="config.side_mode === 'combination' && !isMobile"
        mode="head"
        class="flex-1"
      />
    </div>

    <div class="ml-2 flex items-center">
      <tools />
      <el-dropdown>
        <div class="flex justify-center items-center h-full w-full">
          <span
            class="gva-header-user cursor-pointer flex justify-center items-center gap-1 rounded-lg py-1 pl-1 pr-2 text-slate-800 dark:text-gray-100"
          >
            <CustomPic />
            <span v-show="!isMobile" class="ml-2 max-w-32 truncate text-sm">{{
              userStore.userInfo.nickName
            }}</span>
            <el-icon>
              <arrow-down />
            </el-icon>
          </span>
        </div>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item>
              <span class="font-bold">
                当前角色：{{ userStore.userInfo.authority.authorityName }}
              </span>
            </el-dropdown-item>
            <template v-if="userStore.userInfo.authorities">
              <el-dropdown-item
                v-for="item in authorities.filter(
                  (i) => i.authorityId !== userStore.userInfo.authorityId
                )"
                :key="item.authorityId"
                @click="changeUserAuth(item.authorityId)"
              >
                <span> 切换为：{{ item.authorityName }} </span>
              </el-dropdown-item>
            </template>
            <el-dropdown-item icon="avatar" @click="toPerson">
              个人信息
            </el-dropdown-item>
            <el-dropdown-item icon="reading-lamp" @click="userStore.LoginOut">
              登 出
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>
  </div>
</template>

<script setup lang="ts">
  import type { Authority } from '@/types/user'
  import type { RouteRecordNormalized } from 'vue-router'
  import { config as appConfig } from '@/core/config'
  import tools from './tools.vue'
  import CustomPic from '@/components/customPic/index.vue'
  import { useUserStore } from '@/pinia/modules/user'
  import { useRoute, useRouter } from 'vue-router'
  import { useAppStore } from '@/pinia'
  import { storeToRefs } from 'pinia'
  import { computed } from 'vue'
  import { setUserAuthority } from '@/api/user'
  import { fmtTitle } from '@/utils/fmtRouterTitle'
  import gvaAside from '@/view/layout/aside/index.vue'
  import Logo from '@/components/logo/index.vue'

  const userStore = useUserStore()
  const router = useRouter()
  const route = useRoute()
  const appStore = useAppStore()
  const { device, config } = storeToRefs(appStore)
  const isMobile = computed(() => {
    return device.value === 'mobile'
  })
  const toPerson = () => {
    router.push({ name: 'person' })
  }
  const matched = computed(() => (route.meta.matched || []) as RouteRecordNormalized[])
  const authorities = computed(() => (userStore.userInfo.authorities || []) as Authority[])

  const changeUserAuth = async (id: Authority['authorityId']) => {
    const res = await setUserAuthority({
      authorityId: id
    })
    if (res.code === 0) {
      window.sessionStorage.setItem('needCloseAll', 'true')
      window.sessionStorage.setItem('needToHome', 'true')
      window.location.reload()
    }
  }
</script>

<style scoped lang="scss">
  .gva-header {
    border-bottom: 1px solid var(--gva-line);
  }
  .gva-header-breadcrumb {
    border-left: 1px solid var(--gva-line);
    line-height: 20px;
  }
  .gva-header-user {
    transition: background-color 0.15s ease;
    &:hover {
      background: var(--gva-hover);
    }
  }
</style>
