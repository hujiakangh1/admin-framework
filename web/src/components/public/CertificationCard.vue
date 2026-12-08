<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import type { PublicCertification } from '@/types/blog'
  import { getUrl } from '@/utils/image'
  import { safeBlogImage } from '@/utils/blogMarkdown'
  import { isCertificationExpired } from '@/utils/certifications'
  const props = defineProps<{ item: PublicCertification }>()
  const emit = defineEmits<{ preview: [item: PublicCertification] }>()
  const failed = ref(false)
  const image = computed(() =>
    props.item.imageUrl ? safeBlogImage(getUrl(props.item.imageUrl) || '') : ''
  )
  const verification = computed(() => {
    try {
      const url = new URL(props.item.verificationUrl)
      return url.protocol === 'https:' &&
        url.hostname &&
        !url.username &&
        !url.password
        ? url.href
        : ''
    } catch {
      return ''
    }
  })
  watch(image, () => {
    failed.value = false
  })
</script>
<template>
  <article class="certification-card">
    <button
      v-if="image && !failed"
      class="certification-image"
      type="button"
      :aria-label="`预览${item.name}证书`"
      @click="emit('preview', item)"
    >
      <img
        :src="image"
        :alt="`${item.name}证书`"
        loading="lazy"
        @error="failed = true"
      />
      <span>放大查看 ↗</span>
    </button>
    <div v-else class="certification-placeholder">
      <span aria-hidden="true">✦</span>
      <small>{{ failed ? '证书图片暂时无法加载' : '专业认证' }}</small>
    </div>
    <div class="certification-copy">
      <p class="eyebrow">{{ item.issuer }}</p>
      <h3>{{ item.name }}</h3>
      <p v-if="item.certificateNumber" class="certification-date">
        证书编号 {{ item.certificateNumber }}
      </p>
      <p v-if="item.issuedOn" class="certification-date">
        获证日期 {{ item.issuedOn }}
      </p>
      <p v-if="item.expiresOn" class="certification-date">
        有效期至 {{ item.expiresOn }}
        <span
          v-if="isCertificationExpired(item.expiresOn)"
          class="certification-expired"
          >已过期</span
        >
      </p>
      <a
        v-if="verification"
        :href="verification"
        class="text-link"
        target="_blank"
        rel="noopener noreferrer"
        >查看认证凭证 ↗</a
      >
    </div>
  </article>
</template>
