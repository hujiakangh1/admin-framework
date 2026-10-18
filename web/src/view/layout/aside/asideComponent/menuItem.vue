<template>
  <el-menu-item
    :index="routerInfo.name"
    :style="{
          height: sideHeight
        }"
  >
    <el-icon v-if="routerInfo.meta.icon">
      <component :is="routerInfo.meta.icon" />
    </el-icon>
    <template v-else>
      {{ isCollapse ? routerInfo.meta.title?.[0] : "" }}
    </template>
    <template #title>
      {{ translatedTitle }}
    </template>
  </el-menu-item>
</template>

<script setup lang="ts">
import type { MenuRecord } from '@/types/menu'
import type { Ref } from 'vue'
import {computed, inject} from 'vue'
import { useAppStore } from '@/pinia'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const appStore = useAppStore()
const { config } = storeToRefs(appStore)

defineOptions({
  name: 'MenuItem'
})

const props = defineProps<{ routerInfo: Pick<MenuRecord, 'name' | 'meta'> }>()

const isCollapse = inject<Ref<boolean> | { default: boolean }>('isCollapse', {
  default: false
})

const sideHeight = computed(() => {
  return config.value.layout_side_item_height + 'px'
})

const translatedTitle = computed(() => {
  const title = props.routerInfo?.meta?.title
  if (!title) return ''
  
  try {
    const translation = t(`menuTitles.${title}`)
    if (translation !== `menuTitles.${title}`) {
      return translation
    }
  } catch (e) {
    console.warn('i18n translation error:', e)
  }
  
  return title
})
</script>

<style lang="scss"></style>