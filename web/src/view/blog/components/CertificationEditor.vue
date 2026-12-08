<script setup lang="ts">
  import { useId } from 'vue'
  import type { Certification } from '@/types/blog'
  import { certificationPayload } from './editor'
  import BlogImagePicker from './BlogImagePicker.vue'
  const items = defineModel<Certification[]>({ required: true })
  const prefix = useId()
</script>
<template>
  <section aria-label="认证资质管理" class="certification-editor">
    <h2>认证资质</h2>
    <p class="blog-editor-note">
      支持飞书、金蝶等机构的认证。名称以实际证书为准，例如「金蝶云星空财务中级实施认证」。公开时须填写名称、发证机构，并提供图片或验证链接。
    </p>
    <div
      v-for="(item, index) in items"
      :key="index"
      class="certification-editor-item"
    >
      <h3>认证 {{ index + 1 }}</h3>
      <div class="blog-form-grid">
        <el-form-item label="认证名称" :for="`${prefix}-${index}-name`"
          ><el-input
            :id="`${prefix}-${index}-name`"
            v-model="item.name"
            maxlength="200"
        /></el-form-item>
        <el-form-item label="发证机构" :for="`${prefix}-${index}-issuer`"
          ><el-input
            :id="`${prefix}-${index}-issuer`"
            v-model="item.issuer"
            maxlength="200"
        /></el-form-item>
        <el-form-item label="证书编号" :for="`${prefix}-${index}-number`"
          ><el-input
            :id="`${prefix}-${index}-number`"
            v-model="item.certificateNumber"
            maxlength="100"
            placeholder="可留空，便于访客核验"
        /></el-form-item>
        <el-form-item label="获证日期" :for="`${prefix}-${index}-issued`"
          ><el-date-picker
            :id="`${prefix}-${index}-issued`"
            v-model="item.issuedOn"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="可留空"
        /></el-form-item>
        <el-form-item label="有效期至" :for="`${prefix}-${index}-expires`"
          ><el-date-picker
            :id="`${prefix}-${index}-expires`"
            v-model="item.expiresOn"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="无固定有效期可留空"
        /></el-form-item>
        <el-form-item
          label="验证链接（HTTPS）"
          :for="`${prefix}-${index}-verification`"
          ><el-input
            :id="`${prefix}-${index}-verification`"
            v-model="item.verificationUrl"
            maxlength="1024"
            placeholder="可留空，与证书图片至少提供一项"
        /></el-form-item>
        <el-form-item label="排序（数字越小越靠前）"
          ><el-input-number
            v-model="item.sortOrder"
            :min="-100000"
            :max="100000"
            :precision="0"
        /></el-form-item>
      </div>
      <el-form-item label="证书图片"
        ><BlogImagePicker v-model="item.imageUrl"
      /></el-form-item>
      <div class="certification-editor-controls">
        <el-checkbox v-model="item.isPublic">允许在公开网站展示</el-checkbox>
        <el-checkbox v-model="item.featured">首页精选认证</el-checkbox>
        <el-button type="danger" link @click="items.splice(index, 1)"
          >移除此认证</el-button
        >
      </div>
    </div>
    <el-button
      :disabled="items.length >= 50"
      @click="items.push(certificationPayload())"
      >添加认证</el-button
    >
    <p class="blog-editor-note">
      最多 50 条。仅勾选「首页精选认证」不会公开；移除后需保存站点资料才生效。
    </p>
  </section>
</template>
