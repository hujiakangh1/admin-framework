<script setup lang="ts">
  import { nextTick, reactive, ref } from 'vue'
  import type { InputInstance } from 'element-plus'
  import BlogImagePicker from './BlogImagePicker.vue'
  import {
    buildImage,
    buildTable,
    insertBlock,
    prefixLines,
    wrapSelection,
    type TextEdit
  } from './markdownToolbar'
  const model = defineModel<string>({ default: '' })
  withDefaults(
    defineProps<{ rows?: number; maxlength?: number; placeholder?: string }>(),
    { rows: 16, maxlength: 500000, placeholder: '' }
  )
  const inputRef = ref<InputInstance>()
  const tableDialog = ref(false)
  const imageDialog = ref(false)
  const table = reactive({ rows: 3, cols: 3 })
  const image = reactive({ url: '', alt: '' })
  const headingPrefix = /^#{1,6}\s+/
  const textarea = () => inputRef.value?.textarea
  function range(): [string, number, number] {
    const element = textarea()
    const text = model.value || ''
    return element
      ? [text, element.selectionStart, element.selectionEnd]
      : [text, text.length, text.length]
  }
  async function apply(edit: TextEdit) {
    model.value = edit.text
    await nextTick()
    const element = textarea()
    element?.focus()
    element?.setSelectionRange(edit.selectionStart, edit.selectionEnd)
  }
  const wrap = (before: string, after = before, placeholder = '文本') =>
    apply(wrapSelection(...range(), before, after, placeholder))
  const prefix = (
    value: string | ((_index: number) => string),
    replace?: RegExp
  ) => apply(prefixLines(...range(), value, replace))
  function heading(level: number) {
    prefix(`${'#'.repeat(level)} `, headingPrefix)
  }
  const orderedList = () => prefix((index) => `${index + 1}. `)
  const divider = () => apply(insertBlock(...range(), '---'))
  function codeBlock() {
    const [text, start, end] = range()
    const code = text.slice(start, end) || '代码'
    apply(
      insertBlock(text, start, end, `\`\`\`\n${code}\n\`\`\``, [
        4,
        4 + code.length
      ])
    )
  }
  function insertTable() {
    const { markdown, select } = buildTable(table.rows, table.cols)
    tableDialog.value = false
    apply(insertBlock(...range(), markdown, select))
  }
  function openImageDialog() {
    const [text, start, end] = range()
    Object.assign(image, { url: '', alt: text.slice(start, end).trim() })
    imageDialog.value = true
  }
  function insertImage() {
    if (!image.url) return
    imageDialog.value = false
    apply(insertBlock(...range(), buildImage(image.url, image.alt.trim())))
  }
  function onKeydown(event: KeyboardEvent) {
    if (!(event.ctrlKey || event.metaKey) || event.altKey) return
    const key = event.key.toLowerCase()
    if (key === 'b' || key === 'i') {
      event.preventDefault()
      if (key === 'b') wrap('**')
      else wrap('*')
    }
  }
</script>
<template>
  <div class="markdown-editor">
    <div
      class="markdown-editor-toolbar"
      role="toolbar"
      aria-label="Markdown 工具栏"
    >
      <el-dropdown trigger="click" @command="heading"
        ><el-button size="small">标题</el-button
        ><template #dropdown
          ><el-dropdown-menu
            ><el-dropdown-item :command="2">二级标题</el-dropdown-item
            ><el-dropdown-item :command="3">三级标题</el-dropdown-item
            ><el-dropdown-item :command="4"
              >四级标题</el-dropdown-item
            ></el-dropdown-menu
          ></template
        ></el-dropdown
      >
      <el-button-group
        ><el-button size="small" title="加粗 (Ctrl+B)" @click="wrap('**')"
          ><b>B</b></el-button
        ><el-button size="small" title="斜体 (Ctrl+I)" @click="wrap('*')"
          ><i>I</i></el-button
        ><el-button size="small" title="删除线" @click="wrap('~~')"
          ><s>S</s></el-button
        ><el-button
          size="small"
          title="行内代码"
          @click="wrap('`', '`', 'code')"
          >&lt;/&gt;</el-button
        ></el-button-group
      >
      <el-button-group
        ><el-button size="small" @click="prefix('> ')">引用</el-button
        ><el-button size="small" @click="prefix('- ')">列表</el-button
        ><el-button size="small" @click="orderedList">编号</el-button
        ><el-button size="small" @click="codeBlock">代码块</el-button
        ><el-button size="small" @click="wrap('[', '](https://)', '链接文字')"
          >链接</el-button
        ></el-button-group
      >
      <el-button-group
        ><el-button size="small" @click="tableDialog = true">表格</el-button
        ><el-button size="small" @click="openImageDialog">图片</el-button
        ><el-button size="small" @click="divider"
          >分割线</el-button
        ></el-button-group
      >
    </div>
    <el-input
      ref="inputRef"
      v-model="model"
      type="textarea"
      :rows="rows"
      :maxlength="maxlength"
      :placeholder="placeholder"
      @keydown="onKeydown"
    />
    <el-dialog
      v-model="tableDialog"
      title="插入表格"
      width="360px"
      append-to-body
      ><el-form label-width="80px"
        ><el-form-item label="列数"
          ><el-input-number
            v-model="table.cols"
            :min="1"
            :max="10" /></el-form-item
        ><el-form-item label="数据行数"
          ><el-input-number
            v-model="table.rows"
            :min="1"
            :max="50" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="tableDialog = false">取消</el-button
        ><el-button type="primary" @click="insertTable"
          >插入</el-button
        ></template
      ></el-dialog
    >
    <el-dialog
      v-model="imageDialog"
      title="插入图片"
      width="420px"
      append-to-body
      ><el-form label-position="top"
        ><el-form-item label="图片"
          ><BlogImagePicker v-model="image.url" /></el-form-item
        ><el-form-item label="图片说明（替代文字，可选）"
          ><el-input
            v-model="image.alt"
            maxlength="200"
            placeholder="例如：系统架构图" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="imageDialog = false">取消</el-button
        ><el-button type="primary" :disabled="!image.url" @click="insertImage"
          >插入</el-button
        ></template
      ></el-dialog
    >
  </div>
</template>
