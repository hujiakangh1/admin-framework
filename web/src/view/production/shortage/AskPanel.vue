<script setup lang="ts">
  import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
  import { askShortage, getShortageAsks } from '@/api/shortage'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  import type {
    ShortageCall,
    ShortageKey,
    ShortageLine,
    ShortageModel,
    ShortageStatus
  } from '@/types/shortage'
  import { formatDateTime } from '../../integration/labels'
  import { describeArguments, formatQty, mainReason } from './shortage'

  defineProps<{ model?: ShortageModel }>()
  const emit = defineEmits<{ open: [key: ShortageKey] }>()

  interface Turn {
    key: number
    question: string
    status: ShortageStatus | 'asking' | 'failed'
    calls: ShortageCall[]
    text: string
    note: string
    lines: ShortageLine[]
    askedAt: string // only for turns of an earlier visit
  }

  const examples = [
    '未来两周哪些生产订单会缺料？为什么？',
    '哪些缺料是因为采购到货晚？',
    '最急的缺料该怎么处理？'
  ]

  const turns = ref<Turn[]>([])
  const conversation = ref('')
  const question = ref('')
  const asking = ref<AbortController>()
  const scroller = ref<HTMLElement>()
  let lastKey = 0
  let touched = false // the user has started, so an earlier visit stays away

  const scrollTo = async (selector: string) => {
    await nextTick()
    const box = scroller.value
    const found = box?.querySelectorAll<HTMLElement>(selector)
    const last = found?.[found.length - 1]
    if (box && last) box.scrollTop = last.offsetTop - box.offsetTop
  }

  async function restore() {
    try {
      const reply = await getShortageAsks(20)
      const latest = reply.data?.list?.[0]
      if (reply.code !== 0 || !latest || touched) return
      conversation.value = latest.conversation
      turns.value = reply.data.list
        .filter((one) => one.conversation === latest.conversation)
        .reverse()
        .map((one) => ({
          key: ++lastKey,
          question: one.question,
          status: one.status,
          calls: one.calls ?? [],
          text: one.answer,
          note: one.note,
          lines: [],
          askedAt: one.createdAt
        }))
      scrollTo('.shortage-turn')
    } catch {
      // earlier questions are only a convenience
    }
  }

  async function ask(text: string) {
    const asked = text.trim()
    if (!asked || asking.value) return
    touched = true
    const controller = new AbortController()
    asking.value = controller
    question.value = ''
    turns.value.push({
      key: ++lastKey,
      question: asked,
      status: 'asking',
      calls: [],
      text: '',
      note: '',
      lines: [],
      askedAt: ''
    })
    const turn = turns.value[turns.value.length - 1]!
    scrollTo('.shortage-turn')
    try {
      const reply = await askShortage(
        asked,
        conversation.value,
        (call) => turn.calls.push(call),
        controller.signal
      )
      conversation.value = reply.conversation
      turn.status = reply.status
      turn.calls = reply.calls
      turn.text = reply.text
      turn.note = reply.note
      turn.lines = reply.lines
    } catch (error) {
      if (controller.signal.aborted) turn.status = 'canceled'
      else {
        turn.status = 'failed'
        turn.note =
          error instanceof TypeError
            ? '网络不通，请检查后重试'
            : (error as Error).message
      }
    } finally {
      asking.value = undefined
      scrollTo('.shortage-turn')
    }
  }

  const stop = () => asking.value?.abort()

  function restart() {
    touched = true
    turns.value = []
    conversation.value = ''
  }

  function enter(event: Event) {
    const key = event as KeyboardEvent
    if (key.shiftKey || key.isComposing) return
    key.preventDefault()
    ask(question.value)
  }

  onMounted(restore)
  onBeforeUnmount(stop)
</script>

<template>
  <section class="shortage-ask gva-table-box" aria-label="问缺料">
    <header class="shortage-ask__head">
      <h2>问缺料</h2>
      <el-button
        :disabled="!turns.length || Boolean(asking)"
        size="small"
        @click="restart"
      >
        新对话
      </el-button>
    </header>
    <el-alert
      v-if="model && !model.available"
      :title="`${model.problem}。可以照常提问，回答由系统根据计算结果生成。`"
      type="info"
      :closable="false"
    />

    <div ref="scroller" class="shortage-ask__turns" aria-live="polite">
      <div v-if="!turns.length" class="shortage-ask__empty">
        <p class="shortage-sub">
          数量和原因由系统计算，大模型只负责查询和解释。可以这样问：
        </p>
        <el-button v-for="one in examples" :key="one" @click="ask(one)">
          {{ one }}
        </el-button>
      </div>

      <article v-for="turn in turns" :key="turn.key" class="shortage-turn">
        <div class="shortage-question">{{ turn.question }}</div>
        <div v-if="turn.askedAt" class="shortage-sub">
          {{ formatDateTime(turn.askedAt) }} 的回答，数据可能已经更新
        </div>

        <details
          v-for="(call, index) in turn.calls"
          :key="index"
          class="shortage-call"
        >
          <summary>
            {{ call.title }}
            <span :class="call.error ? 'integration-error' : 'shortage-sub'">
              {{ call.error ? '没有成功' : `${call.rows} 条` }}
            </span>
          </summary>
          <p>
            {{ call.by === 'code' ? '系统' : '大模型' }}发起，用时
            {{ call.millis }} 毫秒
          </p>
          <p>条件：{{ describeArguments(call) }}</p>
          <p v-if="call.error" class="integration-error">{{ call.error }}</p>
          <p v-if="call.documents?.length" class="shortage-call__documents">
            涉及单号：{{ call.documents.join('、') }}
          </p>
        </details>

        <p v-if="turn.status === 'asking'" class="shortage-sub">
          正在{{ turn.calls.length ? '整理回答' : '查询' }}…
        </p>
        <p v-if="turn.status === 'canceled'" class="shortage-sub">已停止。</p>
        <el-alert
          v-if="turn.note"
          :title="turn.note"
          :type="turn.status === 'failed' ? 'error' : 'warning'"
          :closable="false"
        />
        <MarkdownArticle
          v-if="turn.text"
          class="shortage-answer"
          :markdown="turn.text"
        />

        <div v-if="turn.lines.length" class="shortage-evidence">
          <h3>依据：系统计算的 {{ turn.lines.length }} 条缺料</h3>
          <el-table :data="turn.lines" size="small" max-height="260">
            <el-table-column label="订单和物料" min-width="140">
              <template #default="{ row }">
                <el-button type="primary" link @click="emit('open', row)">
                  {{ row.order }}
                </el-button>
                <div class="shortage-sub">
                  {{ row.material }} {{ row.materialName }}
                </div>
              </template>
            </el-table-column>
            <el-table-column label="缺料" width="70" align="right">
              <template #default="{ row }">
                {{ formatQty(row.short, row.unit) }}
              </template>
            </el-table-column>
            <el-table-column label="主要原因" width="88">
              <template #default="{ row }">
                {{ mainReason(row)?.name }}
              </template>
            </el-table-column>
          </el-table>
        </div>
      </article>
    </div>

    <form class="shortage-ask__form" @submit.prevent="ask(question)">
      <el-input
        v-model="question"
        type="textarea"
        :rows="2"
        resize="none"
        maxlength="500"
        aria-label="问题"
        placeholder="例如：MO-DEMO-0008 为什么缺料？"
        @keydown.enter="enter"
      />
      <el-button v-if="asking" @click="stop">停止</el-button>
      <el-button
        v-else
        type="primary"
        native-type="submit"
        :disabled="!question.trim()"
      >
        发送
      </el-button>
    </form>
  </section>
</template>
