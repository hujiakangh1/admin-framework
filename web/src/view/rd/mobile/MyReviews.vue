<script setup lang="ts">
  import { onMounted, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getMyReviews, reviewMine, SignedOutError } from '@/api/rdTimesheet'
  import type { RdReviewItem } from '@/types/rdProject'
  import { askReturnReason, reviewInput } from '../review'

  const emit = defineEmits<{ signedOut: [] }>()

  const status = ref('submitted')
  const items = ref<RdReviewItem[]>()
  const busy = ref(false)

  function fail(error: unknown) {
    if (error instanceof SignedOutError) emit('signedOut')
    else ElMessage.error((error as Error).message)
  }

  async function load() {
    try {
      items.value = await getMyReviews(status.value)
    } catch (error) {
      fail(error)
    }
  }

  async function act(action: 'confirm' | 'return', item: RdReviewItem) {
    const reason = action === 'return' ? await askReturnReason() : ''
    if (reason === undefined) return
    busy.value = true
    try {
      await reviewMine(reviewInput(action, status.value, reason, [item]))
      ElMessage.success(action === 'confirm' ? '已确认' : '已退回')
    } catch (error) {
      fail(error)
    } finally {
      busy.value = false
    }
    await load()
  }

  onMounted(load)
  watch(status, () => {
    items.value = undefined
    void load()
  })
</script>

<template>
  <div class="rd-mobile__week">
    <el-radio-group v-model="status">
      <el-radio value="submitted">待确认</el-radio>
      <el-radio value="confirmed">最近已确认</el-radio>
    </el-radio-group>
  </div>
  <p v-if="items && !items.length" class="rd-mobile__hint">
    {{ status === 'submitted' ? '没有待确认的工时。' : '没有可以退回的工时。' }}
  </p>
  <section
    v-for="item in items"
    :key="`${item.employeeNo}|${item.monday}|${item.target}`"
    class="rd-mobile__line"
  >
    <div class="rd-mobile__label">
      <strong>{{ item.name }} · {{ item.hours }} 小时</strong>
      <span>{{ item.monday.slice(5) }} 起一周</span>
    </div>
    <p>{{ item.label }}</p>
    <p v-for="one in item.days" :key="one.date">
      {{ one.date.slice(5) }}：{{ one.hours }} 小时<span v-if="one.note">
        ，{{ one.note }}</span
      >
    </p>
    <div class="rd-mobile__label rd-mobile__actions">
      <el-button :disabled="busy" @click="act('return', item)">退回</el-button>
      <el-button
        v-if="status === 'submitted'"
        type="primary"
        :disabled="busy"
        @click="act('confirm', item)"
      >
        确认
      </el-button>
    </div>
  </section>
</template>
