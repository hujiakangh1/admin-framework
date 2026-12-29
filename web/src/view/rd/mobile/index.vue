<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    getLoginUrl,
    getMyWeek,
    saveMyWeek,
    signIn,
    SignedOutError,
    timesheetToken
  } from '@/api/rdTimesheet'
  import type { RdLineInput, RdWeek } from '@/types/rdProject'
  import { addDays } from '../rdView'
  import MyReviews from './MyReviews.vue'
  import {
    choices,
    dayTotal,
    editableInput,
    isEditable,
    lineStatus,
    restore
  } from './week'

  defineOptions({ name: 'RdTimesheet' })

  const stateKey = 'rd-timesheet-state'
  const unsavedKey = 'rd-timesheet-unsaved'
  const weekdays = ['一', '二', '三', '四', '五', '六', '日']

  const route = useRoute()
  const router = useRouter()
  const problem = ref('')
  const week = ref<RdWeek>()
  const selected = ref('')
  const tab = ref<'mine' | 'review'>('mine')
  const adding = ref('')
  const dirty = ref(false)
  const busy = ref(false)

  const back = () => `${window.location.origin}/timesheet`
  const day = computed(() =>
    week.value?.days.find((one) => one.date === selected.value)
  )
  const lines = computed(
    () => week.value?.lines.filter((line) => line.date === selected.value) ?? []
  )
  const options = computed(() =>
    week.value ? choices(week.value, selected.value) : []
  )
  const total = computed(
    () => week.value?.lines.reduce((sum, line) => sum + line.hours, 0) ?? 0
  )
  const canEdit = computed(
    () =>
      week.value?.days.some((one) => !one.locked && !one.future) &&
      tab.value === 'mine'
  )

  // crypto.randomUUID is missing on plain http addresses.
  const randomState = () =>
    Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
      byte.toString(16).padStart(2, '0')
    ).join('')

  async function startLogin() {
    problem.value = ''
    const state = randomState()
    sessionStorage.setItem(stateKey, state)
    try {
      window.location.replace(await getLoginUrl(back(), state))
    } catch (error) {
      problem.value = (error as Error).message
    }
  }

  function fail(error: unknown) {
    if (error instanceof SignedOutError) {
      void startLogin()
      return
    }
    ElMessage.error((error as Error).message)
  }

  async function load(monday = '') {
    busy.value = true
    try {
      const loaded = await getMyWeek(monday)
      week.value = loaded
      dirty.value = false
      if (!loaded.days.some((one) => one.date === selected.value)) {
        const past = loaded.days.filter((one) => !one.future)
        selected.value = (past[past.length - 1] ?? loaded.days[0]!).date
      }
    } catch (error) {
      if (!week.value && !(error instanceof SignedOutError)) {
        problem.value = (error as Error).message
      } else {
        fail(error)
      }
    } finally {
      busy.value = false
    }
  }

  async function move(days: number) {
    if (!week.value) return
    if (dirty.value) {
      try {
        await ElMessageBox.confirm(
          '这一周有没保存的工时，离开后会丢失。',
          '提示',
          {
            confirmButtonText: '不保存，离开',
            cancelButtonText: '留在这一周'
          }
        )
      } catch {
        return
      }
    }
    await load(addDays(week.value.monday, days))
  }

  function add(target: string) {
    const option = options.value.find((one) => one.target === target)
    adding.value = ''
    if (!option || !week.value) return
    week.value.lines.push({
      date: selected.value,
      target,
      label: option.label,
      hours: 0,
      note: '',
      status: 'draft',
      reason: ''
    })
    dirty.value = true
  }

  async function save(submit: boolean) {
    if (!week.value || busy.value) return
    const { monday } = week.value
    const input = editableInput(week.value)
    if (submit) {
      try {
        await ElMessageBox.confirm(
          `这一周合计 ${total.value} 小时。提交后不能自己修改，要改请联系项目经理退回。`,
          '提交工时',
          { confirmButtonText: '提交', cancelButtonText: '再看看' }
        )
      } catch {
        return
      }
    }
    busy.value = true
    try {
      await saveMyWeek({ monday, lines: input, submit })
      ElMessage.success(submit ? '已提交，等待确认' : '已保存')
      await load(monday)
    } catch (error) {
      if (error instanceof SignedOutError) {
        // Signing in again leaves the page, so keep the hours for afterwards.
        sessionStorage.setItem(
          unsavedKey,
          JSON.stringify({ monday, lines: input })
        )
      }
      fail(error)
    } finally {
      busy.value = false
    }
  }

  async function open() {
    const unsaved = sessionStorage.getItem(unsavedKey)
    if (!unsaved) return load()
    const { monday, lines } = JSON.parse(unsaved) as {
      monday: string
      lines: RdLineInput[]
    }
    await load(monday)
    if (!week.value) return
    sessionStorage.removeItem(unsavedKey)
    restore(week.value, lines)
    dirty.value = true
    ElMessage.info('刚才没保存的工时已恢复，请重新保存')
  }

  onMounted(async () => {
    document.title = '研发工时'
    const { code, state, error } = route.query
    if (code || error) {
      const expected = sessionStorage.getItem(stateKey)
      sessionStorage.removeItem(stateKey)
      await router.replace({ name: 'RdTimesheet' })
      if (error) {
        problem.value = '你取消了飞书授权'
        return
      }
      if (!expected || state !== expected) {
        problem.value = '登录没有完成，请重新登录'
        return
      }
      try {
        timesheetToken.set(await signIn(String(code), back()))
      } catch (reason) {
        problem.value = (reason as Error).message
        return
      }
    }
    if (timesheetToken.get()) await open()
    else await startLogin()
  })
</script>

<template>
  <main class="rd-mobile">
    <div v-if="problem" class="rd-mobile__center">
      <p role="alert">{{ problem }}</p>
      <el-button type="primary" size="large" @click="startLogin">
        重新登录
      </el-button>
    </div>
    <div v-else-if="!week" class="rd-mobile__center">
      <p>正在打开…</p>
    </div>

    <template v-else>
      <header class="rd-mobile__head">
        <h1>研发工时</h1>
        <span>{{ week.name }}</span>
      </header>

      <el-radio-group
        v-if="week.manages"
        v-model="tab"
        class="rd-mobile__tabs"
        size="large"
      >
        <el-radio-button value="mine">我的工时</el-radio-button>
        <el-radio-button value="review">待我确认</el-radio-button>
      </el-radio-group>

      <MyReviews v-if="tab === 'review'" @signed-out="startLogin" />

      <template v-else>
        <div class="rd-mobile__week">
          <el-button :disabled="busy" aria-label="上一周" @click="move(-7)">
            ‹
          </el-button>
          <strong>
            {{ week.days[0]!.date.slice(5) }} ～
            {{ week.days[6]!.date.slice(5) }} · {{ total }} 小时
          </strong>
          <el-button
            :disabled="busy || week.days[6]!.future"
            aria-label="下一周"
            @click="move(7)"
          >
            ›
          </el-button>
        </div>

        <div class="rd-mobile__days">
          <button
            v-for="(one, index) in week.days"
            :key="one.date"
            type="button"
            :aria-pressed="one.date === selected"
            :disabled="one.future"
            @click="selected = one.date"
          >
            <span>{{ weekdays[index] }}</span>
            <strong>{{ Number(one.date.slice(8)) }}</strong>
            <small>{{ dayTotal(week.lines, one.date) || '–' }}</small>
          </button>
        </div>

        <p v-if="day?.locked" class="rd-mobile__hint">
          这个月已锁定。要更正请联系研发管理员登记调整。
        </p>
        <p v-else-if="!lines.length" class="rd-mobile__hint">
          这一天还没有工时，请在下面选择去向。
        </p>

        <section
          v-for="line in lines"
          :key="line.target"
          class="rd-mobile__line"
        >
          <div class="rd-mobile__label">
            <strong>{{ line.label }}</strong>
            <el-tag :type="lineStatus[line.status]?.type" size="small">
              {{ lineStatus[line.status]?.label }}
            </el-tag>
          </div>
          <p v-if="line.reason" class="rd-mobile__reason">
            退回原因：{{ line.reason }}
          </p>
          <template v-if="isEditable(week, line)">
            <el-input-number
              v-model="line.hours"
              :min="0"
              :max="24"
              :step="0.5"
              step-strictly
              :value-on-clear="0"
              size="large"
              :aria-label="`${line.label} 的工时`"
              @change="dirty = true"
            />
            <span class="rd-mobile__unit">小时</span>
            <el-input
              v-model="line.note"
              maxlength="200"
              placeholder="备注（可不填）"
              :aria-label="`${line.label} 的备注`"
              @input="dirty = true"
            />
          </template>
          <p v-else>
            {{ line.hours }} 小时<span v-if="line.note">，{{ line.note }}</span>
          </p>
        </section>

        <el-select
          v-if="day && !day.locked && !day.future"
          v-model="adding"
          size="large"
          placeholder="＋ 添加项目或其他去向"
          aria-label="添加去向"
          no-data-text="没有可以添加的去向"
          @change="add"
        >
          <el-option
            v-for="option in options"
            :key="option.target"
            :label="option.label"
            :value="option.target"
          />
        </el-select>
      </template>

      <footer v-if="canEdit" class="rd-mobile__foot">
        <el-button size="large" :loading="busy" @click="save(false)">
          保存草稿
        </el-button>
        <el-button
          type="primary"
          size="large"
          :disabled="busy"
          @click="save(true)"
        >
          提交本周
        </el-button>
      </footer>
    </template>
  </main>
</template>

<style lang="scss">
  .rd-mobile {
    box-sizing: border-box;
    height: 100%;
    max-width: 560px;
    margin: 0 auto;
    padding: 16px 16px 96px;
    overflow-y: auto;
    color: var(--el-text-color-primary);
    background: var(--el-bg-color);

    h1 {
      margin: 0;
      font-size: 20px;
      font-weight: 600;
    }

    p {
      margin: 0;
      line-height: 1.6;
    }

    .el-select {
      width: 100%;
    }
  }

  .rd-mobile__center {
    display: grid;
    gap: 16px;
    place-content: center;
    justify-items: center;
    min-height: 60vh;
    text-align: center;
  }

  .rd-mobile__head,
  .rd-mobile__week,
  .rd-mobile__label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .rd-mobile__tabs {
    display: flex;
    margin-top: 16px;

    .el-radio-button {
      flex: 1;
    }

    .el-radio-button__inner {
      width: 100%;
    }
  }

  .rd-mobile__week {
    margin: 16px 0 12px;

    .el-button {
      width: 44px;
      height: 44px;
      font-size: 20px;
    }
  }

  .rd-mobile__days {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 4px;
    margin-bottom: 16px;

    button {
      display: grid;
      justify-items: center;
      gap: 2px;
      padding: 8px 0;
      border: 1px solid var(--el-border-color);
      border-radius: 8px;
      color: inherit;
      background: transparent;
      cursor: pointer;
    }

    button[aria-pressed='true'] {
      border-color: var(--el-color-primary);
      color: var(--el-color-primary);
      background: var(--el-color-primary-light-9);
    }

    button:disabled {
      opacity: 0.4;
      cursor: not-allowed;
    }

    span,
    small {
      font-size: 12px;
    }
  }

  .rd-mobile__hint {
    padding: 8px 0 16px;
    color: var(--el-text-color-secondary);
  }

  .rd-mobile__line {
    margin-bottom: 12px;
    padding: 12px;
    border: 1px solid var(--el-border-color-light);
    border-radius: 8px;

    .rd-mobile__label {
      margin-bottom: 8px;
    }

    .el-input {
      margin-top: 8px;
    }

    .el-input-number .el-input {
      margin-top: 0;
    }
  }

  .rd-mobile__actions {
    margin: 12px 0 0 !important;
  }

  .rd-mobile__unit {
    margin-left: 8px;
  }

  .rd-mobile__reason {
    margin-bottom: 8px !important;
    color: var(--el-color-danger);
  }

  .rd-mobile__foot {
    position: fixed;
    right: 0;
    bottom: 0;
    left: 0;
    display: flex;
    max-width: 560px;
    margin: 0 auto;
    padding: 12px 16px calc(12px + env(safe-area-inset-bottom));
    border-top: 1px solid var(--el-border-color-light);
    background: var(--el-bg-color);

    .el-button {
      flex: 1;
    }
  }
</style>
