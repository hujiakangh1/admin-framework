<template>
  <el-sub-menu
    ref="subMenu"
    :index="routerInfo.name"
    class="gva-sub-menu dark:text-slate-300 relative"
  >
    <template #title>
      <div
        v-if="!isCollapse"
        class="flex items-center"
        :style="{
          height: sideHeight
        }"
      >
        <el-icon v-if="routerInfo.meta.icon">
          <component :is="routerInfo.meta.icon" />
        </el-icon>
        <span>{{ translatedTitle }}</span>
      </div>
      <template v-else>
        <el-icon v-if="routerInfo.meta.icon">
          <component :is="routerInfo.meta.icon" />
        </el-icon>
        <span>{{ translatedTitle }}</span>
      </template>
    </template>
    <slot />
  </el-sub-menu>
</template>

<script setup lang="ts">
  import type { MenuRecord } from '@/types/menu'
  import type { Ref } from 'vue'
  import { inject, computed } from 'vue'
  import { useAppStore } from '@/pinia'
  import { storeToRefs } from 'pinia'
  import { useI18n } from 'vue-i18n'

  const { t } = useI18n()
  const appStore = useAppStore()
  const { config } = storeToRefs(appStore)

  defineOptions({
    name: 'AsyncSubmenu'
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

<style lang="scss">
  .gva-sub-menu {
    .el-sub-menu__title {
      height: v-bind('sideHeight') !important;
    }
  }
</style>