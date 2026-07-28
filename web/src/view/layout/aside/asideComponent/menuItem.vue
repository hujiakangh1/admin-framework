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
      {{ isCollapse ? routerInfo.meta.title[0] : "" }}
    </template>
    <template #title>
      {{ translatedTitle }}
    </template>
  </el-menu-item>
</template>

<script setup>
import {computed, inject} from 'vue'
import { useAppStore } from '@/pinia'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { config } = storeToRefs(appStore)

defineOptions({
  name: 'MenuItem'
})

const props = defineProps({
  routerInfo: {
    default: function () {
      return null
    },
    type: Object
  }
})

const isCollapse = inject('isCollapse', {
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