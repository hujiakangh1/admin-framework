<template>
  <main class="public-page public-not-found" aria-labelledby="not-found-title">
    <p class="public-section-label">404</p>
    <h1 id="not-found-title">页面不存在</h1>
    <p>该公开页面可能已移动，或暂未对外提供。</p>
    <nav aria-label="返回公开页面">
      <RouterLink class="public-button public-button--primary" to="/">返回首页</RouterLink>
      <RouterLink class="public-button public-button--secondary" to="/articles">技术文章</RouterLink>
      <RouterLink class="public-button public-button--secondary" to="/cases">项目案例</RouterLink>
    </nav>
  </main>
</template>
