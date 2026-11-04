<script setup lang="ts">
  import { onMounted, ref, watch } from 'vue'
  import { useRoute } from 'vue-router'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import '@/style/public.scss'
  const { profile, load } = usePublicProfile()
  const route = useRoute()
  const open = ref(false)
  const portal = ref<HTMLElement | null>(null)
  watch(
    () => route.path,
    () => {
      open.value = false
      portal.value?.scrollTo({ top: 0 })
    }
  )
  onMounted(() => load())
</script>
<template>
  <div ref="portal" class="public-portal">
    <a class="skip-link" href="#public-content">跳至正文</a>
    <header class="public-header">
      <RouterLink to="/" class="public-brand"
        ><span class="brand-symbol" aria-hidden="true">E<span>↗</span></span
        ><span
          >{{ profile?.brandName || '工程手记'
          }}<small>ERP / ENGINEERING</small></span
        ></RouterLink
      ><button
        class="mobile-toggle"
        :aria-expanded="open"
        aria-controls="public-nav"
        @click="open = !open"
      >
        {{ open ? '关闭菜单' : '导航菜单' }}
      </button>
      <nav id="public-nav" :class="{ open }" aria-label="主导航">
        <RouterLink to="/" exact-active-class="current">首页</RouterLink
        ><RouterLink to="/cases" active-class="current">项目案例</RouterLink
        ><RouterLink to="/articles" active-class="current">技术文章</RouterLink
        ><RouterLink to="/certifications" active-class="current"
          >认证资质</RouterLink
        ><RouterLink to="/about" active-class="current"
          >关于我 <span aria-hidden="true">↗</span></RouterLink
        >
      </nav>
    </header>
    <main id="public-content" class="public-main"><RouterView /></main>
    <footer class="public-footer">
      <span
        >{{ profile?.brandName || '工程手记' }} ·
        将业务问题，写成工程答案。</span
      ><span
        >© {{ new Date().getFullYear() }}
        <RouterLink to="/admin">内容管理 ↗</RouterLink></span
      >
    </footer>
  </div>
</template>
