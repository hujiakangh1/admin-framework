<script setup lang="ts">
  import { computed, watch } from 'vue'
  import { getPublicArticle } from '@/api/blog/public'
  import { usePublicDetail } from '@/composables/usePublicContent'
  import { renderBlogMarkdown } from '@/utils/blogMarkdown'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import PublicNotFound from '@/view/public/not-found.vue'
  const { item, loading, error, missing, load } =
    usePublicDetail(getPublicArticle)
  const toc = computed(() =>
    item.value ? renderBlogMarkdown(item.value.contentMarkdown).toc : []
  )
  watch(item, (value) => {
    if (value) document.title = `${value.title} · 技术文章`
  })
</script>
<template>
  <ContentState
    v-if="loading"
    state="loading"
    title="正在加载文章"
    description="请稍候。"
  /><ContentState
    v-else-if="error"
    state="error"
    title="文章暂时无法加载"
    description="请检查网络后重试。"
    @retry="load"
  /><PublicNotFound v-else-if="missing" embedded />
  <article v-else-if="item" class="public-detail">
    <RouterLink to="/articles" class="text-link">← 全部文章</RouterLink>
    <header class="detail-heading">
      <h1>{{ item.title }}</h1>
      <p class="detail-meta">
        <time v-if="item.publishedAt" :datetime="item.publishedAt">{{
          new Date(item.publishedAt).toLocaleDateString('zh-CN')
        }}</time>
        <span>技术文章</span>
      </p>
      <p class="detail-summary">{{ item.summary }}</p>
    </header>
    <div class="article-layout">
      <MarkdownArticle :markdown="item.contentMarkdown" />
      <aside v-if="toc.length" class="article-toc" aria-label="文章目录">
        <strong>本文目录</strong
        ><a
          v-for="heading in toc"
          :key="heading.id"
          :href="`#${heading.id}`"
          :class="{ nested: heading.depth === 3 }"
          >{{ heading.text }}</a
        >
      </aside>
    </div>
    <div class="detail-links">
      <RouterLink to="/cases">继续了解项目实践 ↗</RouterLink
      ><RouterLink to="/about">关于我与联系渠道 ↗</RouterLink>
    </div>
  </article>
</template>
