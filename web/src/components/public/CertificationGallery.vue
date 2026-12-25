<script setup lang="ts">
  import { computed, nextTick, onDeactivated, ref } from 'vue'
  import type { PublicCertification } from '@/types/blog'
  import { publicCertifications } from '@/utils/certifications'
  import { getUrl } from '@/utils/image'
  import { safeBlogImage } from '@/utils/blogMarkdown'
  import CertificationCard from './CertificationCard.vue'
  const props = defineProps<{
    items: readonly Readonly<PublicCertification>[]
  }>()
  const items = computed(() => publicCertifications(props.items))
  const selected = ref<PublicCertification | null>(null)
  const dialog = ref<HTMLDialogElement | null>(null)
  const previewFailed = ref(false)
  const image = computed(() =>
    selected.value ? safeBlogImage(getUrl(selected.value.imageUrl) || '') : ''
  )
  async function preview(item: PublicCertification) {
    selected.value = item
    previewFailed.value = false
    await nextTick()
    dialog.value?.showModal()
  }
  function close() {
    dialog.value?.close()
  }
  // A kept-alive page must not come back with a stale preview.
  onDeactivated(close)
</script>
<template>
  <div class="certification-grid">
    <CertificationCard
      v-for="(item, index) in items"
      :key="index"
      :item="item"
      @preview="preview"
    />
  </div>
  <dialog
    ref="dialog"
    class="certification-lightbox"
    :aria-label="`${selected?.name || ''}证书预览`"
    @close="selected = null"
    @click="$event.target === dialog && close()"
  >
    <template v-if="selected">
      <div class="certification-lightbox-heading">
        <h2>{{ selected.name }}</h2>
        <button type="button" aria-label="关闭证书预览" @click="close">
          关闭 ×
        </button>
      </div>
      <img
        v-if="image && !previewFailed"
        :src="image"
        :alt="`${selected.name}证书`"
        @error="previewFailed = true"
      />
      <p v-else role="status">证书图片暂时无法加载。</p>
    </template>
  </dialog>
</template>
