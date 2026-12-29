<script setup lang="ts">
  import { ref } from 'vue'
  import MonthPanel from './MonthPanel.vue'
  import ProgressPanel from './ProgressPanel.vue'
  import ReviewPanel from './ReviewPanel.vue'
  import '../../integration/integration.scss'

  defineOptions({ name: 'RdTimesheets' })

  const tab = ref('progress')
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>工时管理</h1>
      <p>
        研发人员在飞书里按周填工时。项目工时由项目经理在飞书里确认；研发公共、非研发和项目经理本人的工时在这里确认。
      </p>
    </div>
    <div class="gva-table-box rd-timesheets">
      <el-tabs v-model="tab">
        <el-tab-pane label="填报进度" name="progress" lazy>
          <ProgressPanel />
        </el-tab-pane>
        <el-tab-pane label="确认工时" name="review" lazy>
          <ReviewPanel />
        </el-tab-pane>
        <el-tab-pane label="月末锁定和导出" name="month" lazy>
          <MonthPanel />
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<style lang="scss">
  .rd-timesheets .el-tab-pane {
    padding-top: 16px;
  }
</style>
