<template>
  <div class="authority">
    <warning-bar title="注：右上角头像下拉可切换角色" />
    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="addAuthority(0)"
          >新增角色</el-button
        >
      </div>
      <el-table
        v-loading="tableLoading"
        :data="tableData"
        :tree-props="{ children: 'children', hasChildren: 'hasChildren' }"
        row-key="authorityId"
        style="width: 100%"
      >
        <el-table-column label="角色ID" min-width="180" prop="authorityId" />
        <el-table-column
          align="left"
          label="角色名称"
          min-width="180"
          prop="authorityName"
        />
        <el-table-column align="left" label="操作" width="560">
          <template #default="scope">
            <el-button
              icon="setting"
              type="primary"
              link
              @click="openDrawer(scope.row)"
              >设置权限</el-button
            >
            <el-button
              icon="user"
              type="primary"
              link
              @click="openAssignDrawer(scope.row)"
              >分配给用户</el-button
            >
            <el-button
              icon="plus"
              type="primary"
              link
              @click="addAuthority(scope.row.authorityId)"
              >新增子角色</el-button
            >
            <el-button
              icon="copy-document"
              type="primary"
              link
              @click="copyAuthorityFunc(scope.row)"
              >拷贝</el-button
            >
            <el-button
              icon="edit"
              type="primary"
              link
              @click="editAuthority(scope.row)"
              >编辑</el-button
            >
            <el-button
              icon="delete"
              type="primary"
              link
              @click="deleteAuth(scope.row)"
              >删除</el-button
            >
          </template>
        </el-table-column>
      </el-table>
    </div>
    <!-- 新增角色弹窗 -->
    <el-drawer
      v-model="authorityFormVisible"
      :size="appStore.drawerSize"
      :show-close="false"
    >
      <template #header>
        <div class="flex justify-between items-center">
          <span class="text-lg">{{ authorityTitleForm }}</span>
          <div>
            <el-button @click="closeAuthorityForm">取 消</el-button>
            <el-button
              type="primary"
              :loading="formSubmitting"
              @click="submitAuthorityForm"
              >确 定</el-button
            >
          </div>
        </div>
      </template>
      <el-form
        ref="authorityForm"
        :model="form"
        :rules="rules"
        label-width="80px"
      >
        <el-form-item label="父级角色" prop="parentId">
          <el-cascader
            v-model="form.parentId"
            style="width: 100%"
            :disabled="dialogType === 'add'"
            :options="authorityOptions"
            :props="{
              checkStrictly: true,
              label: 'authorityName',
              value: 'authorityId',
              disabled: 'disabled',
              emitPath: false
            }"
            :show-all-levels="false"
            filterable
          />
        </el-form-item>
        <el-form-item label="角色ID" prop="authorityId">
          <el-input
            v-model="form.authorityId"
            :disabled="dialogType === 'edit'"
            autocomplete="off"
            maxlength="15"
          />
        </el-form-item>
        <el-form-item label="角色名称" prop="authorityName">
          <el-input v-model="form.authorityName" autocomplete="off" />
        </el-form-item>
      </el-form>
    </el-drawer>

    <el-drawer
      v-if="drawer"
      v-model="drawer"
      :size="appStore.drawerSize"
      :title="`角色配置 - ${activeRow.authorityName}`"
      :before-close="beforeDrawerClose"
    >
      <el-tabs
        v-model="activeTab"
        :before-leave="beforeTabLeave"
        type="border-card"
      >
        <el-tab-pane label="角色菜单">
          <Menus ref="menus" :row="activeRow" @changeRow="changeRow" />
        </el-tab-pane>
        <el-tab-pane label="角色api">
          <Apis ref="apis" :row="activeRow" @changeRow="changeRow" />
        </el-tab-pane>
        <el-tab-pane label="资源权限">
          <Datas
            ref="datas"
            :authority="tableData"
            :row="activeRow"
            @changeRow="changeRow"
          />
        </el-tab-pane>
      </el-tabs>
    </el-drawer>

    <!-- 分配给用户抽屉 -->
    <el-drawer
      v-model="assignDrawerVisible"
      :size="appStore.drawerSize"
      :show-close="false"
      destroy-on-close
    >
      <template #header>
        <div class="flex justify-between items-center">
          <span class="text-lg">分配用户 - {{ assignRow.authorityName }}</span>
          <div>
            <el-button @click="assignDrawerVisible = false">取 消</el-button>
            <el-button
              type="primary"
              :loading="assignSubmitting"
              @click="confirmAssign"
              >确 定</el-button
            >
          </div>
        </div>
      </template>
      <warning-bar
        title="注：保存时将全量覆盖该角色的用户关联关系；若用户仅剩此一个角色，移除后其主角色保持不变"
      />
      <div class="gva-search-box">
        <el-form :inline="true" :model="userSearchInfo">
          <el-form-item label="用户名">
            <el-input
              v-model="userSearchInfo.username"
              placeholder="请输入用户名"
            />
          </el-form-item>
          <el-form-item label="昵称">
            <el-input
              v-model="userSearchInfo.nickName"
              placeholder="请输入昵称"
            />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" icon="search" @click="searchUserData"
              >查 询</el-button
            >
            <el-button icon="refresh" @click="resetUserSearch">重 置</el-button>
          </el-form-item>
        </el-form>
      </div>
      <el-table
        ref="userTableRef"
        v-loading="assignLoading"
        :data="userTableData"
        row-key="ID"
        :default-sort="{ prop: 'ID', order: 'descending' }"
        @sort-change="sortChange"
        @select="handleSelect"
        @select-all="handleSelectAll"
      >
        <el-table-column type="selection" width="55" />
        <el-table-column label="ID" prop="ID" width="80" sortable="custom" />
        <el-table-column label="用户名" prop="userName" min-width="120" />
        <el-table-column label="昵称" prop="nickName" min-width="120" />
      </el-table>
      <div class="flex justify-center mt-4">
        <el-pagination
          :current-page="userSearchInfo.page"
          :page-size="userSearchInfo.pageSize"
          :page-sizes="[10, 20, 50]"
          :total="userTotal"
          layout="total, sizes, prev, pager, next"
          @current-change="handleUserPageChange"
          @size-change="handleUserSizeChange"
        />
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
  import {
    getAuthorityList,
    deleteAuthority,
    createAuthority,
    updateAuthority,
    copyAuthority,
    getUsersByAuthorityId,
    setRoleUsers
  } from '@/api/authority'
  import { getUserList } from '@/api/user'

  import Menus from '@/view/superAdmin/authority/components/menus.vue'
  import Apis from '@/view/superAdmin/authority/components/apis.vue'
  import Datas from '@/view/superAdmin/authority/components/datas.vue'
  import WarningBar from '@/components/warningBar/warningBar.vue'

  import { ref, nextTick } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import type { FormInstance, FormRules } from 'element-plus'
  import { useAppStore } from '@/pinia'
  import { toSQLLine } from '@/utils/stringFun'
  import type {
    AuthorityForm,
    AuthorityOption,
    AuthorityPanel,
    AuthorityRecord
  } from '@/types/authority'
  import type { UserListItem } from '@/types/user'

  defineOptions({
    name: 'Authority'
  })

  interface UserRow extends UserListItem {
    ID: number
  }

  interface UserSearchInfo {
    page: number
    pageSize: number
    username: string
    nickName: string
    orderKey?: string
    desc?: boolean
  }

  interface UserTable {
    toggleRowSelection(_row: UserRow, _selected?: boolean): void
  }

  interface SortChange {
    prop: string | null
    order: 'ascending' | 'descending' | null
  }

  interface CopyAuthorityPayload extends Record<string, unknown> {
    authority: AuthorityForm & {
      dataAuthorityId: Array<{ authorityId: number | string }>
    }
    oldAuthorityId: number
  }

  const createAuthorityRecord = (): AuthorityRecord => ({
    authorityId: 0,
    authorityName: '',
    parentId: 0
  })

  const createAuthorityForm = (): AuthorityForm => ({
    authorityId: 0,
    authorityName: '',
    parentId: 0
  })

  const mustUint = (
    _rule: unknown,
    value: unknown,
    callback: (_error?: Error) => void
  ) => {
    if (!/^[0-9]*[1-9][0-9]*$/.test(String(value))) {
      return callback(new Error('请输入正整数'))
    }
    return callback()
  }

  const authorityOptions = ref<AuthorityOption[]>([
    {
      authorityId: 0,
      authorityName: '根角色/严格模式下为当前角色'
    }
  ])
  const drawer = ref(false)
  const dialogType = ref<'add' | 'edit' | 'copy'>('add')
  const activeRow = ref<AuthorityRecord>(createAuthorityRecord())
  const appStore = useAppStore()

  const authorityTitleForm = ref('新增角色')
  const authorityFormVisible = ref(false)
  const apiDialogFlag = ref(false)
  const copyForm = ref<AuthorityRecord>(createAuthorityRecord())

  const form = ref<AuthorityForm>(createAuthorityForm())
  const rules = ref<FormRules<AuthorityForm>>({
    authorityId: [
      { required: true, message: '请输入角色ID', trigger: 'blur' },
      { validator: mustUint, trigger: 'blur', message: '必须为正整数' }
    ],
    authorityName: [
      { required: true, message: '请输入角色名', trigger: 'blur' }
    ],
    parentId: [{ required: true, message: '请选择父角色', trigger: 'blur' }]
  })

  const tableData = ref<AuthorityRecord[]>([])
  const tableLoading = ref(false)
  const formSubmitting = ref(false)

  // 查询
  const getTableData = async () => {
    tableLoading.value = true
    try {
      const table = await getAuthorityList()
      if (table.code === 0) {
        tableData.value = table.data
      }
    } finally {
      tableLoading.value = false
    }
  }

  getTableData()

  const changeRow = (key: keyof AuthorityRecord, value: unknown) => {
    Object.assign(activeRow.value, { [key]: value })
  }
  const menus = ref<AuthorityPanel>()
  const apis = ref<AuthorityPanel>()
  const datas = ref<AuthorityPanel>()
  const activeTab = ref('0')
  const panes = () => [menus.value, apis.value, datas.value]

  // 当前标签页有未保存的修改时询问：保存 / 放弃修改 / 留在当前页
  const confirmLeavePane = async (pane?: AuthorityPanel): Promise<boolean> => {
    if (!pane?.needConfirm) return true
    try {
      await ElMessageBox.confirm(
        '当前标签页有未保存的修改，是否保存？',
        '未保存的修改',
        {
          confirmButtonText: '保存',
          cancelButtonText: '放弃修改',
          distinguishCancelAndClose: true,
          type: 'warning'
        }
      )
    } catch (action) {
      if (action === 'cancel') {
        pane.reset()
        return true
      }
      return false
    }
    return pane.save()
  }

  const beforeTabLeave = (
    _activeName: string | number,
    oldActiveName: string | number
  ) => confirmLeavePane(panes()[Number(oldActiveName)])

  const beforeDrawerClose = async (done: () => void) => {
    if (await confirmLeavePane(panes()[Number(activeTab.value)])) {
      done()
    }
  }
  // 拷贝角色
  const copyAuthorityFunc = (row: AuthorityRecord) => {
    authorityTitleForm.value = '拷贝角色'
    dialogType.value = 'copy'
    form.value = {
      authorityId: Number(row.authorityId),
      authorityName: row.authorityName,
      parentId: Number(row.parentId)
    }
    copyForm.value = row
    setOptions()
    authorityForm.value?.clearValidate()
    authorityFormVisible.value = true
  }
  const openDrawer = (row: AuthorityRecord) => {
    activeTab.value = '0'
    activeRow.value = row
    drawer.value = true
  }
  // 删除角色
  const deleteAuth = async (row: AuthorityRecord) => {
    try {
      await ElMessageBox.confirm(
        `确定删除角色「${row.authorityName}」吗？删除后无法恢复。`,
        '删除角色',
        {
          confirmButtonText: '删除',
          cancelButtonText: '取消',
          type: 'warning'
        }
      )
    } catch {
      return
    }
    // 失败原因由请求拦截器统一提示
    try {
      const res = await deleteAuthority({ authorityId: row.authorityId })
      if (res.code === 0) {
        ElMessage({ type: 'success', message: '删除成功!' })
        getTableData()
      }
    } catch {
      // 网络等异常已由请求拦截器提示
    }
  }
  // 初始化表单
  const authorityForm = ref<FormInstance>()
  const initForm = () => {
    if (authorityForm.value) {
      authorityForm.value.resetFields()
    }
    form.value = createAuthorityForm()
  }
  // 关闭窗口
  const closeAuthorityForm = () => {
    initForm()
    authorityFormVisible.value = false
    apiDialogFlag.value = false
  }
  // 确定弹窗

  const saveAuthorityForm = async () => {
    form.value.authorityId = Number(form.value.authorityId)
    if (dialogType.value === 'add') {
      const res = await createAuthority(form.value)
      return res.code === 0 ? '添加成功!' : ''
    }
    if (dialogType.value === 'edit') {
      const res = await updateAuthority(form.value)
      return res.code === 0 ? '编辑成功!' : ''
    }
    const data: CopyAuthorityPayload = {
      authority: {
        authorityId: form.value.authorityId,
        authorityName: form.value.authorityName,
        parentId: form.value.parentId,
        dataAuthorityId: copyForm.value.dataAuthorityId ?? []
      },
      oldAuthorityId: Number(copyForm.value.authorityId)
    }
    const res = await copyAuthority(data)
    return res.code === 0 ? '复制成功!' : ''
  }

  // 失败时保留表单内容，方便修改后重试；失败原因由请求拦截器统一提示
  const submitAuthorityForm = async () => {
    if (formSubmitting.value || !authorityForm.value) return
    const valid = await authorityForm.value.validate().catch(() => false)
    if (!valid) return
    formSubmitting.value = true
    try {
      const message = await saveAuthorityForm()
      if (message) {
        ElMessage({ type: 'success', message })
        getTableData()
        closeAuthorityForm()
      }
    } catch {
      // 网络等异常已由请求拦截器提示
    } finally {
      formSubmitting.value = false
    }
  }
  const setOptions = () => {
    authorityOptions.value = [
      {
        authorityId: 0,
        authorityName: '根角色(严格模式下为当前用户角色)'
      }
    ]
    setAuthorityOptions(tableData.value, authorityOptions.value, false)
  }
  const setAuthorityOptions = (
    authorityData: AuthorityRecord[],
    optionsData: AuthorityOption[],
    disabled: boolean
  ) => {
    authorityData.forEach((item) => {
      if (item.children && item.children.length) {
        const option = {
          authorityId: item.authorityId,
          authorityName: item.authorityName,
          disabled: disabled || item.authorityId === form.value.authorityId,
          children: []
        }
        setAuthorityOptions(
          item.children,
          option.children,
          disabled || item.authorityId === form.value.authorityId
        )
        optionsData.push(option)
      } else {
        const option = {
          authorityId: item.authorityId,
          authorityName: item.authorityName,
          disabled: disabled || item.authorityId === form.value.authorityId
        }
        optionsData.push(option)
      }
    })
  }
  // 增加角色
  const addAuthority = (parentId: number) => {
    initForm()
    authorityTitleForm.value = '新增角色'
    dialogType.value = 'add'
    form.value.parentId = parentId
    setOptions()
    authorityFormVisible.value = true
  }
  // 编辑角色
  const editAuthority = (row: AuthorityRecord) => {
    setOptions()
    authorityTitleForm.value = '编辑角色'
    dialogType.value = 'edit'
    form.value = {
      authorityId: Number(row.authorityId),
      authorityName: row.authorityName,
      parentId: Number(row.parentId)
    }
    setOptions()
    authorityForm.value && authorityForm.value.clearValidate()
    authorityFormVisible.value = true
  }

  // 分配给用户
  const assignDrawerVisible = ref(false)
  const assignRow = ref<AuthorityRecord>(createAuthorityRecord())
  const userTableData = ref<UserRow[]>([])
  const userTotal = ref(0)
  const userSearchInfo = ref<UserSearchInfo>({
    page: 1,
    pageSize: 10,
    username: '',
    nickName: '',
    orderKey: 'id',
    desc: true
  })
  const assignLoading = ref(false)
  const assignSubmitting = ref(false)
  const userTableRef = ref<UserTable>()

  const selectedUserIds = ref<Set<number>>(new Set())

  const openAssignDrawer = async (row: AuthorityRecord) => {
    assignRow.value = row
    userSearchInfo.value = { page: 1, pageSize: 10, username: '', nickName: '' }
    selectedUserIds.value = new Set()
    assignDrawerVisible.value = true
    const res = await getUsersByAuthorityId(Number(row.authorityId))
    if (res.code === 0 && res.data) {
      selectedUserIds.value = new Set(res.data)
    }
    getUserData()
  }

  const getUserData = async () => {
    assignLoading.value = true
    const res = await getUserList(userSearchInfo.value)
    if (res.code === 0) {
      userTableData.value = res.data.list as UserRow[]
      userTotal.value = res.data.total
      await nextTick()
      userTableData.value.forEach((user) => {
        userTableRef.value &&
          userTableRef.value.toggleRowSelection(
            user,
            selectedUserIds.value.has(user.ID)
          )
      })
    }
    assignLoading.value = false
  }

  const handleSelect = (selection: UserRow[], row: UserRow) => {
    if (selection.some((user) => user.ID === row.ID)) {
      selectedUserIds.value.add(row.ID)
    } else {
      selectedUserIds.value.delete(row.ID)
    }
  }

  const handleSelectAll = (selection: UserRow[]) => {
    const selectedIds = new Set(selection.map((user) => user.ID))
    userTableData.value.forEach((user) => {
      if (selectedIds.has(user.ID)) {
        selectedUserIds.value.add(user.ID)
      } else {
        selectedUserIds.value.delete(user.ID)
      }
    })
  }

  const sortChange = ({ prop, order }: SortChange) => {
    if (prop) {
      userSearchInfo.value.orderKey = prop === 'ID' ? 'id' : toSQLLine(prop)
      userSearchInfo.value.desc = order === 'descending'
    }
    getUserData()
  }

  const searchUserData = () => {
    userSearchInfo.value.page = 1
    getUserData()
  }

  const resetUserSearch = () => {
    userSearchInfo.value = { page: 1, pageSize: 10, username: '', nickName: '' }
    getUserData()
  }

  const handleUserPageChange = (page: number) => {
    userSearchInfo.value.page = page
    getUserData()
  }

  const handleUserSizeChange = (size: number) => {
    userSearchInfo.value.pageSize = size
    userSearchInfo.value.page = 1
    getUserData()
  }

  const confirmAssign = async () => {
    assignSubmitting.value = true
    try {
      const res = await setRoleUsers({
        authorityId: Number(assignRow.value.authorityId),
        userIds: [...selectedUserIds.value]
      })
      if (res.code === 0) {
        ElMessage({ type: 'success', message: '分配成功!' })
        assignDrawerVisible.value = false
      }
    } catch {
      ElMessage({ type: 'error', message: '分配失败，请重试' })
    }
    assignSubmitting.value = false
  }
</script>

<style lang="scss">
  .authority {
    .el-input-number {
      margin-left: 15px;
      span {
        display: none;
      }
    }
  }
  .tree-content {
    margin-top: 10px;
    height: calc(100vh - 158px);
    overflow: auto;
  }
</style>
