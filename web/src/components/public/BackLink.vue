<script setup lang="ts">
  import { useRouter } from 'vue-router'
  import { returnToPrevious } from '@/utils/publicNavigation'
  defineProps<{ to: string }>()
  const router = useRouter()
</script>
<template>
  <RouterLink v-slot="{ href, navigate }" :to="to" custom>
    <a
      :href="href"
      class="text-link"
      @click="returnToPrevious($event, router, to) || navigate($event)"
      ><slot
    /></a>
  </RouterLink>
</template>
