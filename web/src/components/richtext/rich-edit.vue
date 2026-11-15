<template>
  <div class="richtext-wrapper border border-solid border-gray-100 h-full z-10">
    <Toolbar
      :editor="editorRef"
      :default-config="toolbarConfig"
      mode="default"
    />
    <Editor
      v-model="valueHtml"
      class="overflow-y-hidden mt-0.5"
      style="height: 18rem"
      :default-config="editorConfig"
      mode="default"
      @onCreated="handleCreated"
      @onChange="change"
    />
  </div>
</template>

<script setup lang="ts">
  import '@wangeditor/editor/dist/css/style.css' // 引入 css

  import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
  import { Editor, Toolbar } from '@wangeditor/editor-for-vue'
  import type { IDomEditor, IEditorConfig, IToolbarConfig } from '@wangeditor/editor'

  import { ElMessage } from 'element-plus'
  import { getUrl } from '@/utils/image'
  import { loadUploadPolicies, uploadFile } from '@/api/fileUploadAndDownload'
  import { getUploadedFile } from '@/utils/uploadResponse'
  import { validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'

  const emits = defineEmits<{
    change: [editor: IDomEditor]
    'update:modelValue': [value: string]
  }>()

  const change = (editor: IDomEditor) => {
    emits('change', editor)
    emits('update:modelValue', valueHtml.value)
  }

  const props = defineProps({
    modelValue: {
      type: String,
      default: ''
    }
  })

  const editorRef = shallowRef<IDomEditor>()
  const valueHtml = ref('')

  const toolbarConfig: Partial<IToolbarConfig> = {}
  const uploadImageConfig = {
    // The current server policy is checked in customUpload before any request.
    maxFileSize: Number.MAX_SAFE_INTEGER,
    allowedFileTypes: ['image/jpeg', 'image/png', 'image/webp', 'image/gif'],
    async customUpload(
      file: File,
      insertFn: (_url: string, _alt?: string, _href?: string) => void
    ) {
      try {
        const policy = (await loadUploadPolicies()).richtext
        const message = validateUpload(file, policy)
        if (message) throw new Error(message)
        await validateImageDimensions(file, policy)
        const data = new FormData()
        data.append('file', file)
        data.append('scene', 'richtext')
        data.append('visibility', 'public')
        data.append('temporary', 'true')
        const response = await uploadFile(data)
        const result = getUploadedFile(response)
        if (!result.ok) throw new Error(result.message)
        insertFn(getUrl(result.file.url), result.file.name)
      } catch (error) {
        ElMessage.error(error instanceof Error ? error.message : '图片上传失败，请重试')
      }
    }
  }

  const editorConfig: Partial<IEditorConfig> = {
    placeholder: '请输入内容...',
    MENU_CONF: { uploadImage: uploadImageConfig }
  }

  // 组件销毁时，也及时销毁编辑器
  onBeforeUnmount(() => {
    const editor = editorRef.value
    if (editor == null) return
    editor.destroy()
  })

  const handleCreated = (editor: IDomEditor) => {
    editorRef.value = editor
    valueHtml.value = props.modelValue
  }

  watch(
    () => props.modelValue,
    () => {
      valueHtml.value = props.modelValue
    }
  )
</script>

<style scoped lang="scss">
  .richtext-wrapper {
    :deep(.w-e-text-container [data-slate-editor]) {
      h1 {
        font-size: 2em;
        font-weight: 700;
      }

      h2 {
        font-size: 1.5em;
        font-weight: 700;
      }

      h3 {
        font-size: 1.17em;
        font-weight: 700;
      }

      h4 {
        font-size: 1em;
        font-weight: 700;
      }

      h5 {
        font-size: 0.83em;
        font-weight: 700;
      }

      h6 {
        font-size: 0.67em;
        font-weight: 700;
      }

      ul,
      ol {
        margin: 1em 0;
        padding-left: 2em;
      }

      ul {
        list-style-type: disc;
      }

      ol {
        list-style-type: decimal;
      }

      li {
        margin: 0.25em 0;
      }

      a {
        color: var(--el-color-primary, #409eff);
        text-decoration: underline;
      }
    }

    :deep(.w-e-text-container [data-slate-editor] ul ul) {
      list-style-type: circle;
    }

    :deep(.w-e-text-container [data-slate-editor] ul ul ul) {
      list-style-type: square;
    }

    :deep(.w-e-text-container [data-slate-editor] ol ol) {
      list-style-type: lower-alpha;
    }

    :deep(.w-e-text-container [data-slate-editor] ol ol ol) {
      list-style-type: lower-roman;
    }
  }
</style>
