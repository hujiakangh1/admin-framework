<template>
  <component
    :is="menuComponent"
    v-if="!routerInfo.hidden"
    :router-info="routerInfo"
  >
    <template v-if="routerInfo.children && routerInfo.children.length">
      <AsideComponent
        v-for="item in routerInfo.children"
        :key="item.name"
        :router-info="item"
      />
    </template>
  </component>
</template>

<script setup lang="ts">
  import type { MenuRecord } from '@/types/menu'
  import MenuItem from './menuItem.vue'
  import AsyncSubmenu from './asyncSubmenu.vue'
  import { computed } from 'vue'

  defineOptions({
    name: 'AsideComponent'
  })

  interface MenuNode extends Pick<MenuRecord, 'name' | 'meta' | 'hidden'> {
    children?: MenuNode[]
  }
  const props = withDefaults(defineProps<{
    routerInfo: MenuNode
    mode?: string
  }>(), { mode: 'vertical' })

  const menuComponent = computed(() => {
    if (
      props.routerInfo.children &&
      props.routerInfo.children?.filter((item) => !item.hidden).length
    ) {
      return AsyncSubmenu
    } else {
      return MenuItem
    }
  })
</script>
