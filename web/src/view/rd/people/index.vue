<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import {
    getRdBenefits,
    getRdPeople,
    saveRdBenefits,
    saveRdPeople
  } from '@/api/rdProject'
  import type { RdPerson } from '@/types/rdProject'
  import { parsePeople } from '../rdView'
  import '../../integration/integration.scss'

  defineOptions({ name: 'RdPeople' })

  const people = ref<RdPerson[]>([])
  const benefits = ref('')
  const keyword = ref('')
  const failed = ref(false)
  const busy = ref(false)
  const editing = ref<RdPerson>()
  const isNew = ref(false)
  const importing = ref(false)
  const pasted = ref('')

  const shown = computed(() => {
    const word = keyword.value.trim()
    return people.value.filter((one) =>
      [one.employeeNo, one.name, one.department].some((text) =>
        text.includes(word)
      )
    )
  })

  async function load() {
    try {
      const [list, names] = await Promise.all([getRdPeople(), getRdBenefits()])
      if (list.code !== 0 || names.code !== 0) throw new Error()
      people.value = list.data
      benefits.value = names.data.join('\n')
      failed.value = false
    } catch {
      failed.value = true
    }
  }

  async function save(list: RdPerson[]) {
    busy.value = true
    try {
      const reply = await saveRdPeople(list)
      if (reply.code !== 0) return
      ElMessage.success(`已保存 ${list.length} 人`)
      editing.value = undefined
      importing.value = false
      pasted.value = ''
      await load()
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      busy.value = false
    }
  }

  function importPeople() {
    try {
      void save(parsePeople(pasted.value))
    } catch (error) {
      ElMessage.error((error as Error).message)
    }
  }

  async function saveBenefits() {
    busy.value = true
    try {
      const names = benefits.value.split('\n').map((name) => name.trim())
      const reply = await saveRdBenefits(names.filter(Boolean))
      if (reply.code === 0) ElMessage.success('受益部门已保存')
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      busy.value = false
    }
  }

  function edit(person?: RdPerson) {
    isNew.value = !person
    editing.value = person
      ? { ...person }
      : { employeeNo: '', name: '', department: '', enabled: true }
  }

  onMounted(load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>人员和部门</h1>
      <p>
        只有名单里已启用的人能从飞书打开工时页面。工号要与飞书里的工号一致。
      </p>
    </div>
    <el-alert
      v-if="failed"
      title="加载失败，请刷新页面重试。"
      type="error"
      :closable="false"
      class="integration-alert"
    />

    <div class="gva-table-box">
      <div class="integration-toolbar">
        <el-input
          v-model="keyword"
          clearable
          placeholder="工号、姓名或部门"
          style="width: 220px"
        />
        <div class="integration-toolbar__actions">
          <el-button @click="importing = true">批量添加</el-button>
          <el-button type="primary" @click="edit()">添加人员</el-button>
        </div>
      </div>
      <el-table :data="shown" row-key="employeeNo" empty-text="还没有研发人员">
        <el-table-column label="工号" prop="employeeNo" min-width="110" />
        <el-table-column label="姓名" prop="name" min-width="110" />
        <el-table-column label="部门" prop="department" min-width="140" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
              {{ row.enabled ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="80" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="edit(row)">修改</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div class="gva-table-box" style="margin-top: 16px">
      <h2>受益部门</h2>
      <p class="integration-muted">
        填“非研发”工时时要选择的部门，每行一个。去掉的部门不能再选，已填的工时保留。
      </p>
      <el-input
        v-model="benefits"
        type="textarea"
        :rows="5"
        aria-label="受益部门"
        style="max-width: 420px; margin: 12px 0"
      />
      <div>
        <el-button :disabled="busy || failed" @click="saveBenefits">
          保存受益部门
        </el-button>
      </div>
    </div>

    <el-dialog
      :model-value="Boolean(editing)"
      :title="isNew ? '添加人员' : '修改人员'"
      width="min(440px, 92vw)"
      @close="editing = undefined"
    >
      <el-form v-if="editing" label-width="60px">
        <el-form-item label="工号">
          <el-input v-model="editing.employeeNo" :disabled="!isNew" />
        </el-form-item>
        <el-form-item label="姓名">
          <el-input v-model="editing.name" />
        </el-form-item>
        <el-form-item label="部门">
          <el-input v-model="editing.department" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="editing.enabled" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editing = undefined">取消</el-button>
        <el-button type="primary" :loading="busy" @click="save([editing!])">
          保存
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="importing" title="批量添加" width="min(560px, 92vw)">
      <p class="integration-muted">
        从 Excel
        复制“工号、姓名、部门”三列粘贴到这里，每行一人。工号已存在时会更新并启用。
      </p>
      <el-input
        v-model="pasted"
        type="textarea"
        :rows="10"
        aria-label="人员名单"
        style="margin-top: 12px"
      />
      <template #footer>
        <el-button @click="importing = false">取消</el-button>
        <el-button
          type="primary"
          :loading="busy"
          :disabled="!pasted.trim()"
          @click="importPeople"
        >
          添加
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>
