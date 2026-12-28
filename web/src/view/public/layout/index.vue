<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRoute } from 'vue-router'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import { usePublicVisits } from '@/composables/usePublicVisits'
  import { safeBlogImage } from '@/utils/blogSafeUrl'
  import { getUrl } from '@/utils/image'
  import { reportVisit } from '@/utils/visitReport'
  import '@/style/public.scss'
  type Theme = 'light' | 'dark'
  const THEME_KEY = 'public-theme'
  const { profile, load } = usePublicProfile()
  const route = useRoute()
  const open = ref(false)
  const portal = ref<HTMLElement | null>(null)
  const { visitKey } = usePublicVisits(portal)
  const theme = ref<Theme>('light')
  const logo = computed(() =>
    safeBlogImage(getUrl(profile.value?.brandLogoUrl || '') || '')
  )
  const logoFailed = ref(false)
  watch(logo, () => {
    logoFailed.value = false
  })
  function initialTheme(): Theme {
    try {
      const saved = window.localStorage.getItem(THEME_KEY)
      if (saved === 'light' || saved === 'dark') return saved
    } catch {
      // Storage can be unavailable in private mode; fall back to the system.
    }
    return window.matchMedia?.('(prefers-color-scheme: dark)').matches
      ? 'dark'
      : 'light'
  }
  function toggleTheme() {
    theme.value = theme.value === 'dark' ? 'light' : 'dark'
    try {
      window.localStorage.setItem(THEME_KEY, theme.value)
    } catch {
      // Ignore storage failures; the toggle still works for this visit.
    }
  }
  watch(
    () => route.path,
    () => {
      open.value = false
    }
  )
  watch(
    () => route.path,
    (path) => {
      // The layout is still here while a visitor leaves for the login page.
      if (route.meta.public) reportVisit(path, route.query.ref)
    },
    { immediate: true }
  )
  onMounted(() => {
    theme.value = initialTheme()
    load()
  })
</script>
<template>
  <div ref="portal" class="public-portal" :data-theme="theme">
    <a class="skip-link" href="#public-content">跳至正文</a>
    <header class="public-header">
      <RouterLink to="/" class="public-brand"
        ><img
          v-if="logo && !logoFailed"
          class="brand-logo"
          :src="logo"
          alt=""
          @error="logoFailed = true"
        /><span v-else class="brand-symbol" aria-hidden="true"
          >E<span>↗</span></span
        ><span
          >{{ profile?.brandName || '工程手记'
          }}<small>ERP / ENGINEERING</small></span
        ></RouterLink
      >
      <div class="header-actions">
        <nav id="public-nav" :class="{ open }" aria-label="主导航">
          <RouterLink to="/" exact-active-class="current">首页</RouterLink
          ><RouterLink to="/cases" active-class="current">项目案例</RouterLink
          ><RouterLink to="/articles" active-class="current"
            >技术文章</RouterLink
          ><RouterLink to="/certifications" active-class="current"
            >认证资质</RouterLink
          ><RouterLink to="/projects" active-class="current"
            >开源项目</RouterLink
          ><RouterLink to="/about" active-class="current"
            >关于我 <span aria-hidden="true">↗</span></RouterLink
          >
        </nav>
        <button
          class="theme-toggle"
          type="button"
          :aria-label="theme === 'dark' ? '切换到浅色模式' : '切换到深色模式'"
          :title="theme === 'dark' ? '浅色模式' : '深色模式'"
          @click="toggleTheme"
        >
          <span aria-hidden="true">{{ theme === 'dark' ? '☀' : '☾' }}</span>
        </button>
        <button
          class="mobile-toggle"
          type="button"
          :aria-expanded="open"
          aria-controls="public-nav"
          @click="open = !open"
        >
          {{ open ? '关闭菜单' : '导航菜单' }}
        </button>
      </div>
    </header>
    <main id="public-content" class="public-main">
      <RouterView v-slot="{ Component }">
        <!-- Detail pages follow the route, so they must not outlive it. -->
        <KeepAlive
          :exclude="['PublicArticleDetail', 'PublicCaseDetail']"
          :max="10"
        >
          <component :is="Component" :key="visitKey" />
        </KeepAlive>
      </RouterView>
    </main>
    <footer class="public-footer">
      <span
        >{{ profile?.brandName || '工程手记' }} ·
        将业务问题，写成工程答案。</span
      ><span>本站会记录访问情况</span
      ><span>© {{ new Date().getFullYear() }}</span>
    </footer>
  </div>
</template>
