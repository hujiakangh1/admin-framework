<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getRdProject, saveRdMembers, setRdPhase } from '@/api/rdProject'
  import type { RdMember, RdPerson, RdProjectDetail } from '@/types/rdProject'
  import { formatDateTime } from '../../integration/labels'
  import {
    beijingToday,
    kindLabel,
    labelOf,
    stageOptions,
    statusChoices,
    statusType,
    treatmentOptions
  } from '../rdView'
  import ProjectForm from './ProjectForm.vue'

  type PhaseKind = 'status' | 'stage' | 'treatment'

  const props = defineProps<{ id: number; people: RdPerson[] }>()
  const emit = defineEmits<{ close: []; changed: [] }>()

  const detail = ref<RdProjectDetail>()
  const failed = ref(false)
  const editing = ref(false)
  const busy = ref(false)
  const members = ref<RdMember[]>()
  const kind = ref<PhaseKind>()
  const form = reactive({
    value: '',
    effectiveFrom: '',
    approvalNo: '',
    reason: ''
  })

  const choices = computed(() => {
    if (kind.value === 'status') return statusChoices(latest('status'))
    const all = kind.value === 'stage' ? stageOptions : treatmentOptions
    return all.filter((one) => one.value !== latest(kind.value ?? ''))
  })
  const hint = computed(() => {
    if (kind.value === 'status')
      return '生效日及以后按新状态判断能否填工时，之前的日期不受影响。'
    if (kind.value === 'stage')
      return '改为研究阶段时，资本化的项目会同时改为费用化。'
    return '由财务填写。只有开发阶段能资本化，生效日最早为本月 1 日。'
  })

  // The last change may start in the future, so it can differ from today.
  function latest(of: string) {
    const phases = detail.value?.phases.filter((one) => one.kind === of) ?? []
    return phases[phases.length - 1]?.value ?? ''
  }

  const nameOf = (employeeNo: string) =>
    props.people.find((one) => one.employeeNo === employeeNo)?.name ??
    employeeNo

  async function load() {
    try {
      const reply = await getRdProject(props.id)
      if (reply.code !== 0) throw new Error()
      detail.value = reply.data
      failed.value = false
    } catch {
      failed.value = true
    }
  }

  async function done() {
    editing.value = false
    kind.value = undefined
    members.value = undefined
    emit('changed')
    await load()
  }

  function startPhase(next: PhaseKind) {
    kind.value = next
    Object.assign(form, {
      value: choices.value[0]?.value ?? '',
      effectiveFrom: beijingToday(),
      approvalNo: '',
      reason: ''
    })
  }

  function startMembers() {
    members.value = detail.value?.members.map((one) => ({ ...one })) ?? []
    Object.assign(form, { approvalNo: '', reason: '' })
  }

  function addMember() {
    members.value?.push({
      employeeNo: '',
      startDate: beijingToday(),
      endDate: ''
    })
  }

  async function run(action: () => Promise<{ code: number }>) {
    busy.value = true
    try {
      const reply = await action()
      if (reply.code !== 0) return
      ElMessage.success('已保存')
      await done()
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      busy.value = false
    }
  }

  const savePhase = () =>
    run(() => setRdPhase(kind.value!, { projectId: props.id, ...form }))
  const saveMembers = () =>
    run(() =>
      saveRdMembers({
        projectId: props.id,
        members: members.value!.map(({ employeeNo, startDate, endDate }) => ({
          employeeNo,
          startDate,
          endDate: endDate ?? ''
        })),
        approvalNo: form.approvalNo,
        reason: form.reason
      })
    )

  onMounted(load)
</script>

<template>
  <el-drawer
    model-value
    :title="detail ? `${detail.code} ${detail.name}` : '项目'"
    size="min(760px, 100vw)"
    @close="emit('close')"
  >
    <el-alert
      v-if="failed"
      title="加载失败，请关闭后重试。"
      type="error"
      :closable="false"
    />
    <div v-if="detail" class="rd-project">
      <el-descriptions :column="1" border>
        <el-descriptions-item label="状态">
          <el-tag :type="statusType(detail.status)" size="small">
            {{ labelOf(detail.status) }}
          </el-tag>
          <el-button
            v-if="latest('status') !== 'closed'"
            link
            type="primary"
            @click="startPhase('status')"
          >
            变更状态
          </el-button>
        </el-descriptions-item>
        <el-descriptions-item label="阶段">
          {{ labelOf(detail.stage) }}
          <el-button link type="primary" @click="startPhase('stage')">
            变更阶段
          </el-button>
        </el-descriptions-item>
        <el-descriptions-item label="核算方式">
          {{ labelOf(detail.treatment) }}
          <el-button link type="primary" @click="startPhase('treatment')">
            变更核算方式
          </el-button>
        </el-descriptions-item>
        <el-descriptions-item label="项目经理">
          {{ detail.managerName }}（{{ detail.managerNo }}）
        </el-descriptions-item>
        <el-descriptions-item label="计划">
          {{ detail.startDate }} ～ {{ detail.endDate }}
        </el-descriptions-item>
        <el-descriptions-item label="预算">
          {{ detail.budget.toLocaleString('zh-CN') }} 元
        </el-descriptions-item>
        <el-descriptions-item label="立项审批编号">
          {{ detail.approvalNo || '—' }}
        </el-descriptions-item>
        <el-descriptions-item label="范围">
          <span class="rd-project__text">{{ detail.scope || '—' }}</span>
        </el-descriptions-item>
      </el-descriptions>
      <el-button class="rd-project__edit" @click="editing = true">
        修改项目
      </el-button>

      <div class="rd-project__title">
        <h2>成员（{{ detail.members.length }}）</h2>
        <el-button @click="startMembers">修改成员</el-button>
      </div>
      <el-table
        :data="detail.members"
        size="small"
        empty-text="还没有成员，添加后才能填工时"
      >
        <el-table-column label="姓名" min-width="100">
          <template #default="{ row }">
            {{ row.name }}（{{ row.employeeNo }}）
          </template>
        </el-table-column>
        <el-table-column label="加入" prop="startDate" width="110" />
        <el-table-column label="退出" width="110">
          <template #default="{ row }">{{ row.endDate || '—' }}</template>
        </el-table-column>
      </el-table>

      <div class="rd-project__title"><h2>变更记录</h2></div>
      <el-timeline>
        <el-timeline-item
          v-for="change in detail.changes"
          :key="change.id"
          :timestamp="formatDateTime(change.createdAt)"
        >
          <strong>{{ kindLabel(change.kind) }}</strong>
          <span v-if="change.effectiveFrom">
            （{{ change.effectiveFrom }} 起）
          </span>
          <p class="rd-project__text">
            <template v-if="change.kind !== 'create'"
              >{{ change.before || '（空）' }} → </template
            >{{ change.after || '（空）' }}
          </p>
          <p class="integration-muted">
            <span v-if="change.reason">原因：{{ change.reason }}</span>
            <span v-if="change.approvalNo"> 审批：{{ change.approvalNo }}</span>
          </p>
        </el-timeline-item>
      </el-timeline>
    </div>

    <ProjectForm
      v-if="editing"
      :project="detail"
      :people="people"
      @close="editing = false"
      @saved="done"
    />

    <el-dialog
      :model-value="Boolean(kind)"
      append-to-body
      :title="`变更${kindLabel(kind ?? '')}`"
      width="min(480px, 94vw)"
      @close="kind = undefined"
    >
      <p class="integration-muted">{{ hint }}</p>
      <el-form label-width="84px" style="margin-top: 12px">
        <el-form-item label="改为" required>
          <el-radio-group v-model="form.value">
            <el-radio
              v-for="one in choices"
              :key="one.value"
              :value="one.value"
            >
              {{ one.label }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="生效日" required>
          <el-date-picker
            v-model="form.effectiveFrom"
            value-format="YYYY-MM-DD"
            :clearable="false"
          />
        </el-form-item>
        <el-form-item label="审批编号">
          <el-input v-model="form.approvalNo" maxlength="64" />
        </el-form-item>
        <el-form-item
          :label="kind === 'treatment' ? '判断依据' : '变更原因'"
          required
        >
          <el-input
            v-model="form.reason"
            type="textarea"
            :rows="3"
            maxlength="500"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="kind = undefined">取消</el-button>
        <el-button type="primary" :loading="busy" @click="savePhase">
          保存
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      :model-value="Boolean(members)"
      append-to-body
      title="修改成员"
      width="min(720px, 96vw)"
      @close="members = undefined"
    >
      <div
        v-for="(member, index) in members"
        :key="index"
        class="rd-project__member"
      >
        <el-select
          v-model="member.employeeNo"
          filterable
          placeholder="选择人员"
          style="width: 200px"
        >
          <el-option
            v-for="one in people.filter(
              (person) =>
                person.enabled || person.employeeNo === member.employeeNo
            )"
            :key="one.employeeNo"
            :label="`${nameOf(one.employeeNo)}（${one.employeeNo}）`"
            :value="one.employeeNo"
          />
        </el-select>
        <el-date-picker
          v-model="member.startDate"
          value-format="YYYY-MM-DD"
          :clearable="false"
          aria-label="加入日期"
          style="width: 150px"
        />
        <el-date-picker
          v-model="member.endDate"
          value-format="YYYY-MM-DD"
          placeholder="未退出"
          aria-label="退出日期"
          style="width: 150px"
        />
        <el-button link type="danger" @click="members?.splice(index, 1)">
          移除
        </el-button>
      </div>
      <el-button @click="addMember">添加成员</el-button>
      <el-form label-width="84px" style="margin-top: 16px">
        <el-form-item label="审批编号">
          <el-input v-model="form.approvalNo" maxlength="64" />
        </el-form-item>
        <el-form-item label="变更原因" required>
          <el-input v-model="form.reason" maxlength="500" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="members = undefined">取消</el-button>
        <el-button type="primary" :loading="busy" @click="saveMembers">
          保存
        </el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>

<style lang="scss">
  .rd-project__text {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .rd-project__edit {
    margin-top: 12px;
  }

  .rd-project__title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin: 24px 0 12px;

    h2 {
      margin: 0;
      font-size: 16px;
      font-weight: 600;
    }
  }

  .rd-project__member {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
  }
</style>
