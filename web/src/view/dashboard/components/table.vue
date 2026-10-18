<template>
  <div>
    <el-table :data="tableData" stripe style="width: 100%">
      <el-table-column prop="ranking" label="序号" width="80" align="center" />
      <el-table-column prop="message" label="更新内容" show-overflow-tooltip />
      <el-table-column prop="author" label="模块" width="140" />
      <el-table-column prop="date" label="状态" width="180" />
    </el-table>
  </div>
</template>

<script setup lang="ts">
  import { ref } from 'vue'

  const tableData = ref([
    { ranking: 1, message: '框架初始化完成，可开始创建业务模块', author: '基础框架', date: '已就绪' },
    { ranking: 2, message: '权限、菜单和 API 管理已准备完成', author: '系统管理', date: '已就绪' },
    { ranking: 3, message: '代码生成和模板配置支持按项目扩展', author: '开发工具', date: '可配置' },
    { ranking: 4, message: '请根据部署环境配置数据库和对象存储', author: '运行配置', date: '待确认' }
  ])
</script>

<style scoped lang="scss"></style>
