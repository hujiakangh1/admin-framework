<template>
  <ul class="m-0 list-none p-0">
    <li
      v-for="(item, index) in notices"
      :key="index"
      class="flex gap-3 py-3 first:pt-0 last:pb-0 [&:not(:last-child)]:border-0 [&:not(:last-child)]:border-b [&:not(:last-child)]:border-solid [&:not(:last-child)]:border-[var(--gva-line)]"
    >
      <span class="mt-1.5 h-2 w-2 shrink-0 rounded-full" :class="item.dotClass" />
      <div class="min-w-0 flex-1">
        <div class="flex items-center justify-between gap-2 text-xs">
          <span class="font-medium" :class="item.textClass">{{ item.typeTitle }}</span>
          <span class="shrink-0 text-[var(--gva-muted)]">{{ item.time }}</span>
        </div>
        <p class="m-0 mt-1 text-sm leading-relaxed text-[var(--gva-ink)]">
          {{ item.title }}
        </p>
      </div>
    </li>
  </ul>
</template>

<script setup lang="ts">

  const notices = [
    {
      typeTitle: '通知',
      time: '今天',
      title: '欢迎使用 GVA Framework Admin，祝你开发顺利！',
      dotClass: 'bg-cyan-500',
      textClass: 'text-cyan-700 dark:text-cyan-300'
    },
    {
      typeTitle: '更新',
      time: '2天前',
      title: '系统已更新至最新版本，修复了已知问题并优化了性能。',
      dotClass: 'bg-emerald-500',
      textClass: 'text-emerald-700 dark:text-emerald-300'
    },
    {
      typeTitle: '安全',
      time: '3天前',
      title: '请定期更新系统以获取最新安全补丁和功能增强。',
      dotClass: 'bg-amber-500',
      textClass: 'text-amber-700 dark:text-amber-300'
    },
    {
      typeTitle: '提示',
      time: '5天前',
      title: '建议定期备份数据库，确保数据安全可靠。',
      dotClass: 'bg-violet-500',
      textClass: 'text-violet-700 dark:text-violet-300'
    }
  ]
</script>

<style scoped lang="scss"></style>

