<template>
  <section v-if="channels.length" class="public-contact-panel" aria-labelledby="contact-title">
    <div>
      <p class="public-section-label">联系与协作</p>
      <h2 id="contact-title">从一次具体的问题开始</h2>
    </div>
    <ul>
      <li v-for="channel in channels" :key="`${channel.kind}-${channel.label}-${channel.value}`">
        <a v-if="channel.kind === 'email'" :href="`mailto:${channel.value}`">{{ channel.label || channel.value }}</a>
        <a
          v-else-if="channel.kind === 'externalLink'"
          :href="channel.value"
          target="_blank"
          rel="noopener noreferrer"
        >{{ channel.label || '访问公开链接' }}</a>
        <div v-else-if="channel.kind === 'qrCode' && isValidQrCode(channel.value)" class="public-contact-panel__qr">
          <img :src="resolvePublicMediaUrl(channel.value)" :alt="channel.label || '联系二维码'" @error="hideQrCode(channel.value)" />
          <span>{{ channel.label || '扫码联系' }}</span>
        </div>
      </li>
    </ul>
  </section>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'
  import type { ContactChannel } from '@/types/blog'
  import { resolvePublicMediaUrl } from '@/utils/image'

  const props = defineProps<{ channels?: readonly ContactChannel[] | null }>()
  const failedQrCodes = ref(new Set<string>())

  const isHttpUrl = (value: string) => {
    try {
      const url = new URL(value)
      return url.protocol === 'https:' || url.protocol === 'http:'
    } catch {
      return false
    }
  }

  const isValidQrCode = (value: string) =>
    Boolean(resolvePublicMediaUrl(value)) && !failedQrCodes.value.has(value)
  const channels = computed(() =>
    (props.channels ?? []).filter((channel) => {
      if (!channel.isPublic || !channel.value.trim()) return false
      if (channel.kind === 'email') return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(channel.value)
      if (channel.kind === 'qrCode') return isValidQrCode(channel.value)
      return channel.kind === 'externalLink' ? isHttpUrl(channel.value) : false
    })
  )
  const hideQrCode = (value: string) => {
    failedQrCodes.value = new Set([...failedQrCodes.value, value])
  }
</script>
