<script setup lang="ts">
  import { ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    createVisitorLink,
    deleteVisitorLink,
    renameVisitorLink
  } from '@/api/blog/admin'
  import type { VisitorLink } from '@/types/blog'
  import { visitorLinkUrl } from '@/utils/visits'
  defineProps<{ links: VisitorLink[]; loading: boolean }>()
  const emit = defineEmits<{ changed: []; view: [id: number] }>()
  const open = ref(false)
  const editing = ref<VisitorLink>()
  const name = ref('')
  const error = ref('')
  const busy = ref(false)
  function edit(link?: VisitorLink) {
    editing.value = link
    name.value = link?.name ?? ''
    error.value = ''
    open.value = true
  }
  async function save() {
    if (busy.value) return
    const value = name.value.trim()
    if (!value) {
      error.value = '请填写名字'
      return
    }
    busy.value = true
    error.value = ''
    try {
      const response = editing.value
        ? await renameVisitorLink(editing.value.id, value)
        : await createVisitorLink(value)
      if (response.code !== 0) {
        error.value = response.msg || '保存失败，请重试'
        return
      }
      ElMessage.success(
        editing.value ? '已改名' : '已生成，点击「复制链接」即可使用'
      )
      open.value = false
      emit('changed')
    } catch {
      error.value = '保存失败，请检查网络后重试'
    } finally {
      busy.value = false
    }
  }
  async function copy(link: VisitorLink) {
    try {
      await navigator.clipboard.writeText(visitorLinkUrl(link.code))
      ElMessage.success(`已复制「${link.name}」的链接`)
    } catch {
      ElMessage.error('复制失败，请选中链接手动复制')
    }
  }
  async function remove(link: VisitorLink) {
    try {
      await ElMessageBox.confirm(
        `删除「${link.name}」后，再有人打开这个链接将不再归到它名下，已有的访问记录会保留。不能恢复，是否继续？`,
        '删除专属链接',
        { type: 'warning' }
      )
    } catch {
      return
    }
    if (busy.value) return
    busy.value = true
    try {
      const response = await deleteVisitorLink(link.id)
      if (response.code === 0) {
        ElMessage.success('已删除')
        emit('changed')
      }
    } catch {
      ElMessage.error('删除失败，请重试')
    } finally {
      busy.value = false
    }
  }
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleString('zh-CN') : '还没有人打开'
</script>
<template>
  <div>
    <p class="blog-editor-note">
      给每份简历生成一个链接，有人打开就知道是哪一份带来的。对方只会看到一串随机字符，看不到名字。也可以把「?ref=代码」加在任意文章或案例地址后面。
    </p>
    <div class="blog-toolbar">
      <el-button type="primary" @click="edit()">新建专属链接</el-button>
    </div>
    <el-table
      v-loading="loading"
      :data="links"
      row-key="id"
      empty-text="还没有专属链接，点击「新建专属链接」生成第一个。"
    >
      <el-table-column prop="name" label="名字" min-width="140" />
      <el-table-column label="链接" min-width="260">
        <template #default="{ row }">
          <span class="visit-link-url">{{ visitorLinkUrl(row.code) }}</span>
          <el-button link type="primary" @click="copy(row)">复制链接</el-button>
        </template>
      </el-table-column>
      <el-table-column prop="visits" label="访问（近 180 天）" width="140" />
      <el-table-column label="最近访问" width="170">
        <template #default="{ row }">{{ date(row.lastVisitAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="190" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="emit('view', row.id)"
            >查看记录</el-button
          >
          <el-button link type="primary" :disabled="busy" @click="edit(row)"
            >改名</el-button
          >
          <el-button link type="danger" :disabled="busy" @click="remove(row)"
            >删除</el-button
          >
        </template>
      </el-table-column>
    </el-table>
    <el-dialog
      v-model="open"
      :title="editing ? '修改名字' : '新建专属链接'"
      width="min(460px, 95vw)"
      :close-on-click-modal="false"
      :show-close="!busy"
    >
      <el-form label-position="top" @submit.prevent="save">
        <el-form-item label="名字（只有你能看到）" :error="error">
          <el-input
            v-model="name"
            maxlength="50"
            show-word-limit
            placeholder="例如：XX公司-简历"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :disabled="busy" @click="open = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
