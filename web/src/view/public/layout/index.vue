<template>
  <div class="public-portal">
    <header class="public-header">
      <div class="public-shell public-header__inner">
        <RouterLink class="public-brand" to="/">ERP 专业咨询</RouterLink>
        <button
          class="public-menu-button"
          type="button"
          :aria-expanded="menuOpen"
          aria-controls="public-navigation"
          @click="menuOpen = !menuOpen"
        >导航</button>
        <nav id="public-navigation" class="public-nav" :class="{ 'is-open': menuOpen }" aria-label="主导航">
          <RouterLink to="/" @click="menuOpen = false">首页</RouterLink>
          <RouterLink to="/cases" @click="menuOpen = false">项目案例</RouterLink>
          <RouterLink to="/articles" @click="menuOpen = false">技术文章</RouterLink>
          <RouterLink to="/about" @click="menuOpen = false">关于</RouterLink>
        </nav>
      </div>
    </header>
    <main class="public-main"><router-view /></main>
    <footer class="public-footer">
      <div class="public-shell public-footer__inner">
        <p>面向金蝶云星空的工程实践与专业咨询。</p>
        <p>以公开资料为准。</p>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
  import { ref } from 'vue'
  import '@/style/public.scss'

  const menuOpen = ref(false)
</script>
