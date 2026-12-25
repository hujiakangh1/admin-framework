<script setup lang="ts">
  import { computed, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import { getPublicArticle } from '@/api/blog/public'
  import { usePageDescription } from '@/composables/usePageDescription'
  import { usePublicDetail } from '@/composables/usePublicContent'
  import { renderBlogMarkdown } from '@/utils/blogMarkdown'
  import { jumpToAnchor } from '@/utils/publicNavigation'
  import BackLink from '@/components/public/BackLink.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import PublicNotFound from '@/view/public/not-found.vue'
  defineOptions({ name: 'PublicArticleDetail' })
  const router = useRouter()
  const { item, loading, error, missing, load } =
    usePublicDetail(getPublicArticle)
  const toc = computed(() =>
    item.value ? renderBlogMarkdown(item.value.contentMarkdown).toc : []
  )
  usePageDescription(() => item.value?.seoDescription)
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
    <BackLink to="/articles">← 返回技术文章</BackLink>
    <header class="detail-heading">
      <p class="eyebrow">
        ENGINEERING NOTES
        <time v-if="item.publishedAt">{{
          new Date(item.publishedAt).toLocaleDateString('zh-CN')
        }}</time>
      </p>
      <h1>{{ item.title }}</h1>
      <p>{{ item.summary }}</p>
    </header>
    <div class="article-layout" @click="jumpToAnchor($event, router)">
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
