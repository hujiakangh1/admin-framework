<template>
  <p v-if="message" class="m-0 text-sm text-[var(--gva-muted)]">{{ message }}</p>
  <ul v-else class="m-0 list-none p-0">
    <li v-for="item in items" :key="item.id">
      <button type="button" class="gva-notice" @click="open(item)">
        <span class="min-w-0 flex-1 truncate text-sm">{{ item.title }}</span>
        <time class="shrink-0 text-xs text-[var(--gva-muted)]" :datetime="item.date">
          {{ item.date }}
        </time>
      </button>
    </li>
  </ul>
  <el-dialog
    v-model="visible"
    :title="current?.title"
    width="min(720px, 92vw)"
    append-to-body
    destroy-on-close
  >
    <rich-view v-if="current?.content" :model-value="current.content" />
    <p v-else class="m-0 text-sm text-[var(--gva-muted)]">这条公告没有正文。</p>
  </el-dialog>
</template>

<script setup lang="ts">
  import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
  import { getInfoList } from '@/plugin/announcement/api/info'
  import { readNotices, type Notice, type NoticeResult } from './notices'

  // 富文本组件较大，打开公告时才加载
  const RichView = defineAsyncComponent(
    () => import('@/components/richtext/rich-view.vue')
  )

  const PAGE_SIZE = 4
  const result = ref<NoticeResult>()
  const items = computed(() => result.value?.items ?? [])
  const message = computed(() => {
    if (!result.value) return '正在读取公告…'
    if (result.value.state === 'denied') return '当前角色没有查看公告的权限。'
    if (result.value.state === 'failed') return '公告读取失败，请稍后刷新。'
    return items.value.length ? '' : '暂无公告。'
  })

  const visible = ref(false)
  const current = ref<Notice>()
  const open = (item: Notice) => {
    current.value = item
    visible.value = true
  }

  onMounted(async () => {
    result.value = await readNotices(() =>
      getInfoList(
        { page: 1, pageSize: PAGE_SIZE },
        { donNotShowLoading: true, silentError: true }
      )
    )
  })
</script>

<style scoped lang="scss">
  .gva-notice {
    display: flex;
    align-items: baseline;
    gap: 12px;
    width: 100%;
    padding: 9px 10px;
    text-align: left;
    cursor: pointer;
    color: var(--gva-ink);
    background: transparent;
    border: 0;
    border-radius: 8px;
    transition: background-color 0.15s ease;
    &:hover,
    &:focus-visible {
      background: var(--gva-hover);
      outline: none;
    }
    &:focus-visible {
      box-shadow: 0 0 0 2px var(--el-color-primary-light-7);
    }
  }
</style>
