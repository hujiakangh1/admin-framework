<template>
  <div>
    <div class="sticky top-0.5 z-10 pb-2">
      <div class="flex gap-2 items-center mb-2">
        <el-input v-model="filterText" class="flex-1" placeholder="筛选" />
        <el-button type="primary" :loading="saving" @click="relation"
          >确 定</el-button
        >
      </div>
      <div class="flex items-center gap-2">
        <span class="whitespace-nowrap">默认首页：</span>
        <el-select
          :model-value="row.defaultRouter"
          filterable
          placeholder="请选择默认首页"
          class="flex-1"
          @change="handleDefaultRouterChange"
        >
          <el-option
            v-for="item in menuOptions"
            :key="item.value"
            :label="item.label"
            :value="item.value"
          />
        </el-select>
      </div>
    </div>
    <div class="tree-content clear-both">
      <el-scrollbar>
        <el-tree
          ref="menuTree"
          :data="menuTreeData"
          :default-checked-keys="menuTreeIds"
          :props="menuDefaultProps"
          default-expand-all
          highlight-current
          node-key="ID"
          show-checkbox
          :filter-node-method="filterNode"
          @check="nodeChange"
        >
          <template #default="{ node, data }">
            <div class="flex items-center gap-2">
              <span>{{ node.label }}</span>
              <SvgIcon
                v-if="row.defaultRouter === data.name"
                icon="ant-design:home-filled"
                class="inline text-lg text-active"
              />
              <span v-if="data.menuBtn.length">
                <el-button
                  type="primary"
                  link
                  @click.stop="() => OpenBtn(data)"
                >
                  分配按钮
                </el-button>
              </span>
            </div>
          </template>
        </el-tree>
      </el-scrollbar>
    </div>
    <el-dialog v-model="btnVisible" title="分配按钮" destroy-on-close>
      <el-table
        ref="btnTableRef"
        :data="btnData"
        row-key="ID"
        @selection-change="handleSelectionChange"
      >
        <el-table-column type="selection" width="55" />
        <el-table-column label="按钮名称" prop="name" />
        <el-table-column label="按钮备注" prop="desc" />
      </el-table>
      <template #footer>
        <div class="dialog-footer">
          <el-button @click="closeDialog">取 消</el-button>
          <el-button type="primary" @click="enterDialog">确 定</el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
  import {
    getBaseMenuTree,
    getMenuAuthority,
    addMenuAuthority
  } from '@/api/menu'
  import { updateAuthority } from '@/api/authority'
  import { getAuthorityBtnApi, setAuthorityBtnApi } from '@/api/authorityBtn'
  import { nextTick, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { ApiResponse } from '@/types/api'

  defineOptions({
    name: 'Menus'
  })

  interface AuthorityRow {
    authorityId: number | string
    authorityName?: string
    parentId?: number | string
    defaultRouter?: string
  }
  interface MenuButton {
    ID: number | string
    name: string
    desc: string
  }
  interface MenuNode {
    ID: number | string
    menuId?: number | string
    parentId?: number | string
    name?: string
    meta: { title?: string }
    menuBtn: MenuButton[]
    children?: MenuNode[]
  }
  interface MenuTree {
    getCheckedKeys(_leafOnly?: boolean): number[]
    getCheckedNodes(
      _leafOnly?: boolean,
      _includeHalfChecked?: boolean
    ): MenuNode[]
    setCheckedKeys(_keys: number[]): void
    filter(_value: string): void
  }

  const props = defineProps<{ row: AuthorityRow }>()

  const emit = defineEmits(['changeRow'])
  const filterText = ref('')
  const menuTreeData = ref<MenuNode[]>([])
  const menuTreeIds = ref<number[]>([])
  const needConfirm = ref(false)
  const saving = ref(false)
  const menuTree = ref<MenuTree>()
  const menuDefaultProps = ref({
    children: 'children',
    label: function (data: MenuNode) {
      return data.meta.title
    },
    disabled: function (data: MenuNode) {
      if (props.row.defaultRouter !== data.name) return false
      // 只在该节点已勾选时禁用，避免出现“默认首页未勾选却无法勾选”的死锁状态
      const checkedKeys =
        menuTree.value?.getCheckedKeys?.() || menuTreeIds.value
      return checkedKeys.includes(Number(data.ID))
    }
  })

  const menuOptions = ref<Array<{ label: string; value: string }>>([])

  const isExternalRoute = (name?: string) => {
    if (!name) return false
    return name.startsWith('http://') || name.startsWith('https://')
  }

  const findMenuByName = (
    menus: MenuNode[],
    name: string
  ): MenuNode | undefined => {
    for (const item of menus || []) {
      if (item?.name === name) return item
      if (item?.children?.length) {
        const found = findMenuByName(item.children, name)
        if (found) return found
      }
    }
    return undefined
  }

  const buildOptionsFromCheckedLeafMenus = () => {
    const checkedLeafMenus = menuTree.value
      ? menuTree.value.getCheckedNodes(false, true)
      : []
    const options = checkedLeafMenus
      .filter(
        (item): item is MenuNode & { name: string } =>
          Boolean(item.name) && !isExternalRoute(item.name)
      )
      .map((item) => ({
        label: item.meta.title || item.name,
        value: item.name
      }))

    // 确保当前默认首页能正常显示（即使历史数据不一致）
    if (
      props.row.defaultRouter &&
      !options.some((o) => o.value === props.row.defaultRouter)
    ) {
      const found = findMenuByName(menuTreeData.value, props.row.defaultRouter)
      if (found?.name && !isExternalRoute(found.name)) {
        options.push({
          label: found?.meta?.title || found.name,
          value: found.name
        })
      }
    }

    return options
  }

  const refreshDefaultRouterOptions = () => {
    menuOptions.value = buildOptionsFromCheckedLeafMenus()
  }

  const isDefaultRouterAllowed = (routeName: string) => {
    if (!routeName) return false
    const checkedLeafMenus = menuTree.value
      ? menuTree.value.getCheckedNodes(false, true)
      : []
    return checkedLeafMenus.some((item) => item?.name === routeName)
  }

  const init = async () => {
    // 获取所有菜单树
    const res = await getBaseMenuTree()
    menuTreeData.value = (res.data as { menus: MenuNode[] }).menus
    const res1 = await getMenuAuthority({ authorityId: props.row.authorityId })
    const menus = (res1.data as { menus: MenuNode[] }).menus
    const arr: number[] = []
    menus.forEach((item) => {
      // 防止直接选中父级造成全选
      if (!menus.some((same) => same.parentId === item.menuId)) {
        arr.push(Number(item.menuId))
      }
    })
    menuTreeIds.value = arr

    // 确保异步数据加载后，树的勾选状态与选项同步
    await nextTick()
    if (menuTree.value?.setCheckedKeys) {
      menuTree.value.setCheckedKeys(menuTreeIds.value)
      await nextTick()
    }
    refreshDefaultRouterOptions()
  }

  init()

  const setDefault = async (data: { name: string }) => {
    const res = (await updateAuthority({
      authorityId: props.row.authorityId,
      AuthorityName: props.row.authorityName,
      parentId: props.row.parentId,
      defaultRouter: data.name
    })) as unknown as ApiResponse<{ authority: { defaultRouter: string } }>
    if (res.code === 0) {
      relation()
      emit('changeRow', 'defaultRouter', res.data.authority.defaultRouter)
    }
  }

  const handleDefaultRouterChange = (val: string) => {
    // 兜底校验：未勾选菜单不允许被设置为默认首页
    if (!isDefaultRouterAllowed(val)) {
      ElMessage.warning('未勾选的菜单不可设置为默认首页，请先勾选后再选择')
      return
    }
    setDefault({ name: val })
  }

  const nodeChange = () => {
    needConfirm.value = true
    refreshDefaultRouterOptions()
  }
  // 放弃未保存的勾选，恢复到上次保存的状态
  const reset = () => {
    menuTree.value?.setCheckedKeys(menuTreeIds.value)
    needConfirm.value = false
    refreshDefaultRouterOptions()
  }
  // 关联树 确认方法
  const relation = async (): Promise<boolean> => {
    if (saving.value) return false
    const checkArr = menuTree.value?.getCheckedNodes(false, true) ?? []
    saving.value = true
    try {
      const res = await addMenuAuthority({
        menus: checkArr,
        authorityId: props.row.authorityId
      })
      if (res.code !== 0) return false
      menuTreeIds.value = menuTree.value?.getCheckedKeys(true) ?? []
      needConfirm.value = false
      ElMessage({
        type: 'success',
        message: '菜单设置成功!'
      })
      refreshDefaultRouterOptions()
      return true
    } catch {
      return false
    } finally {
      saving.value = false
    }
  }

  defineExpose({ save: relation, reset, needConfirm })

  const btnVisible = ref(false)

  const btnData = ref<MenuButton[]>([])
  const multipleSelection = ref<MenuButton[]>([])
  const btnTableRef = ref()
  let menuID: string | number = ''
  const OpenBtn = async (data: MenuNode) => {
    menuID = data.ID
    const res = (await getAuthorityBtnApi({
      menuID: menuID,
      authorityId: props.row.authorityId
    })) as unknown as ApiResponse<{ selected?: Array<number | string> }>
    if (res.code === 0) {
      openDialog(data)
      await nextTick()
      if (res.data.selected) {
        res.data.selected.forEach((id: number | string) => {
          btnData.value.some((item) => {
            if (item.ID === id) {
              btnTableRef.value.toggleRowSelection(item, true)
            }
          })
        })
      }
    }
  }

  const handleSelectionChange = (val: MenuButton[]) => {
    multipleSelection.value = val
  }

  const openDialog = (data: MenuNode) => {
    btnVisible.value = true
    btnData.value = data.menuBtn
  }

  const closeDialog = () => {
    btnVisible.value = false
  }
  const enterDialog = async () => {
    const selected = multipleSelection.value.map((item) => item.ID)
    const res = await setAuthorityBtnApi({
      menuID,
      selected,
      authorityId: props.row.authorityId
    })
    if (res.code === 0) {
      ElMessage({ type: 'success', message: '设置成功' })
      btnVisible.value = false
    }
  }

  const filterNode = (value: string, data: MenuNode) => {
    if (!value) return true
    // console.log(data.mate.title)
    return (data.meta.title ?? '').indexOf(value) !== -1
  }

  watch(filterText, (val) => {
    menuTree.value?.filter(val)
  })
</script>
