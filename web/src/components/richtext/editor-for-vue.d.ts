// 上游包的 exports 未暴露声明入口；在组件目录补齐其实际 props 与事件契约。
declare module '@wangeditor/editor-for-vue' {
  import type { ComponentOptionsMixin, DefineComponent } from 'vue'
  import type { IDomEditor, IEditorConfig, IToolbarConfig, SlateDescendant } from '@wangeditor/editor'

  interface EditorProps {
    mode?: string
    defaultContent?: SlateDescendant[]
    defaultHtml?: string
    defaultConfig?: Partial<IEditorConfig>
    modelValue?: string
  }

  type EditorEmits = {
    'update:modelValue': (_value: string) => void
    onCreated: (_editor: IDomEditor) => void
    onChange: (_editor: IDomEditor) => void
    onDestroyed: (_editor: IDomEditor) => void
    onMaxLength: (_editor: IDomEditor) => void
    onFocus: (_editor: IDomEditor) => void
    onBlur: (_editor: IDomEditor) => void
    customAlert: IEditorConfig['customAlert']
    customPaste: (_editor: IDomEditor, _event: ClipboardEvent, _callback: (_result: boolean) => void) => void
  }

  export const Editor: DefineComponent<
    EditorProps,
    {},
    {},
    {},
    {},
    ComponentOptionsMixin,
    ComponentOptionsMixin,
    EditorEmits
  >

  export const Toolbar: DefineComponent<{
    editor?: IDomEditor
    mode?: string
    defaultConfig?: Partial<IToolbarConfig>
  }>
}
