<template>
  <div class="mt-2">
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <el-card>
        <template #header>
          <el-divider>GVA Framework Admin</el-divider>
        </template>
        <div class="flex flex-col items-center gap-5 text-center">
          <Logo :size="7" />
          <div>
            <h2 class="text-2xl font-semibold">GVA Framework Admin</h2>
            <p class="mt-2 text-gray-500 dark:text-gray-300">
              面向企业应用开发的全栈基础框架，提供可扩展的权限、代码生成和系统管理能力。
            </p>
          </div>
          <el-button v-if="apiDocsEnabled" type="primary" @click="openApiDocs">打开 API 文档</el-button>
          <p v-else class="text-sm text-gray-500 dark:text-gray-300">
            生产环境未开放 API 文档，请在开发环境查看。
          </p>
        </div>
      </el-card>

      <el-card>
        <template #header>
          <div class="font-semibold">框架信息</div>
        </template>
        <el-descriptions :column="1" border>
          <el-descriptions-item label="当前版本">{{ version }}</el-descriptions-item>
          <el-descriptions-item label="前端技术">Vue 3 + Vite + Element Plus</el-descriptions-item>
          <el-descriptions-item label="后端技术">Go + Gin + GORM</el-descriptions-item>
          <el-descriptions-item label="数据库">MySQL / PostgreSQL / SQLite</el-descriptions-item>
          <el-descriptions-item label="许可证">Apache License 2.0</el-descriptions-item>
        </el-descriptions>
      </el-card>
    </div>

    <el-card class="mt-4">
      <template #header>
        <div class="font-semibold">项目说明</div>
      </template>
      <p class="leading-7 text-gray-600 dark:text-gray-300">
        本项目作为独立开发框架使用。发布和商业化部署时，请保留项目根目录中的 LICENSE 以及
        THIRD_PARTY_NOTICES.md，并根据实际新增模块补充相应的第三方声明。
      </p>
    </el-card>
  </div>
</template>

<script setup lang="ts">
  import packageInfo from '../../../package.json'
  import Logo from '@/components/logo/index.vue'
  import { apiDocsEnabled, openApiDocs } from '@/utils/doc'

  defineOptions({
    name: 'About'
  })

  const version = `v${packageInfo.version}`
</script>
