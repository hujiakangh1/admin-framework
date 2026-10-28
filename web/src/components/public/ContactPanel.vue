<script setup lang="ts">
  import { computed, ref } from 'vue'
  import type { ContactChannel } from '@/types/blog'
  import { safeBlogImage, sanitizeBlogHref } from '@/utils/blogMarkdown'
  import { getUrl } from '@/utils/image'
  const props = defineProps<{ channels: readonly ContactChannel[] }>()
  const failed = ref<Record<string, boolean>>({})
  const channels = computed(() =>
    props.channels.filter((channel) => {
      if (!channel.isPublic) return false
      if (channel.kind === 'email')
        return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(channel.value)
      if (channel.kind === 'qrCode')
        return Boolean(safeBlogImage(getUrl(channel.value) || ''))
      return (
        channel.kind === 'externalLink' &&
        channel.value.startsWith('https://') &&
        Boolean(sanitizeBlogHref(channel.value))
      )
    })
  )
</script>
<template>
  <section v-if="channels.length" id="contact" class="public-contact">
    <div>
      <p class="eyebrow">LET’S CONNECT</p>
      <h2>从一个具体问题开始交流。</h2>
      <p>项目合作、技术探讨，欢迎通过以下渠道联系。</p>
    </div>
    <div class="contact-channels">
      <div v-for="channel in channels" :key="channel.kind + channel.value">
        <a v-if="channel.kind === 'email'" :href="`mailto:${channel.value}`"
          ><strong>{{ channel.label }} ↗</strong
          ><span>{{ channel.value }}</span></a
        ><a
          v-else-if="channel.kind === 'externalLink'"
          :href="channel.value"
          target="_blank"
          rel="noopener noreferrer"
          ><strong>{{ channel.label }} ↗</strong><span>访问外部主页</span></a
        >
        <div v-else class="contact-qr">
          <img
            v-if="!failed[channel.value]"
            :src="safeBlogImage(getUrl(channel.value) || '')"
            :alt="`${channel.label}二维码`"
            loading="lazy"
            @error="failed[channel.value] = true"
          /><strong>{{ channel.label }}</strong
          ><span>{{
            failed[channel.value]
              ? '二维码暂不可用，请使用其他联系渠道。'
              : '使用手机扫描二维码；也可通过其他渠道联系。'
          }}</span>
        </div>
      </div>
    </div>
  </section>
</template>
