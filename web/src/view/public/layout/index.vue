<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRoute } from 'vue-router'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import '@/style/public.scss'
  type Theme = 'light' | 'dark'
  const THEME_KEY = 'public-theme'
  const { profile, load } = usePublicProfile()
  const route = useRoute()
  const open = ref(false)
  const portal = ref<HTMLElement | null>(null)
  const theme = ref<Theme>('light')
  const brand = computed(() => profile.value?.brandName || '工程手记')
  const year = new Date().getFullYear()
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
      portal.value?.scrollTo({ top: 0 })
    }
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
      <RouterLink to="/" class="public-brand">{{ brand }}</RouterLink>
      <div class="header-actions">
        <nav id="public-nav" :class="{ open }" aria-label="主导航">
          <RouterLink to="/articles" active-class="current">文章</RouterLink
          ><RouterLink to="/cases" active-class="current">案例</RouterLink
          ><RouterLink to="/certifications" active-class="current"
            >认证</RouterLink
          ><RouterLink to="/about" active-class="current">关于</RouterLink>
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
          {{ open ? '关闭' : '菜单' }}
        </button>
      </div>
    </header>
    <main id="public-content" class="public-main"><RouterView /></main>
    <footer class="public-footer">
      <div class="footer-columns">
        <div>
          <RouterLink to="/">首页</RouterLink
          ><RouterLink to="/about">关于我与联系</RouterLink>
        </div>
        <div>
          <RouterLink to="/articles">技术文章</RouterLink
          ><RouterLink to="/cases">项目案例</RouterLink
          ><RouterLink to="/certifications">认证资质</RouterLink>
        </div>
        <div>
          <RouterLink to="/admin">内容管理 ↗</RouterLink>
        </div>
      </div>
      <p class="footer-note">
        © {{ year }} {{ brand }} · 将业务问题，写成工程答案。
      </p>
    </footer>
  </div>
</template>
