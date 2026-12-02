<template>
  <div>
    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="addMenu(0)">
          {{ t('menu.addRootMenu') }}
        </el-button>
      </div>

      <!-- 由于此处菜单跟左侧列表一一对应所以不需要分页 pageSize默认999 -->
      <el-table :data="tableData" row-key="ID">
        <el-table-column align="left" label="ID" min-width="100" prop="ID" />
        <el-table-column
          align="left"
          :label="t('menu.displayName')"
          min-width="120"
          prop="authorityName"
        >
          <template #default="scope">
            <span>{{ scope.row.meta.title }}</span>
          </template>
        </el-table-column>
        <el-table-column
          align="left"
          :label="t('menu.icon')"
          min-width="140"
          prop="authorityName"
        >
          <template #default="scope">
            <div v-if="scope.row.meta.icon" class="icon-column">
              <el-icon>
                <component :is="scope.row.meta.icon" />
              </el-icon>
              <span>{{ scope.row.meta.icon }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column
          align="left"
          :label="t('menu.routeName')"
          show-overflow-tooltip
          min-width="160"
          prop="name"
        />
        <el-table-column
          align="left"
          :label="t('menu.routePath')"
          show-overflow-tooltip
          min-width="160"
          prop="path"
        />
        <el-table-column
          align="left"
          :label="t('menu.hidden')"
          min-width="100"
          prop="hidden"
        >
          <template #default="scope">
            <span>{{ scope.row.hidden ? t('menu.hide') : t('menu.show') }}</span>
          </template>
        </el-table-column>
        <el-table-column
          align="left"
          :label="t('menu.parentNode')"
          min-width="90"
          prop="parentId"
        />
        <el-table-column align="left" :label="t('menu.sort')" min-width="70" prop="sort" />
        <el-table-column
          align="left"
          :label="t('menu.componentPath')"
          min-width="360"
          prop="component"
        />
        <el-table-column align="left" fixed="right" :label="t('common.operation')" :min-width="appStore.operateMinWith">
          <template #default="scope">
            <el-button
              type="primary"
              link
              icon="plus"
              @click="addMenu(scope.row.ID)"
            >
              {{ t('menu.addMenu') }}
            </el-button>
            <el-button
              type="primary"
              link
              icon="edit"
              @click="editMenu(scope.row.ID)"
            >
              {{ t('common.edit') }}
            </el-button>
            <el-button
              type="primary"
              link
              icon="user"
              @click="openAssignRoleDrawer(scope.row)"
            >
              {{ t('menu.assignRole') }}
            </el-button>
            <el-button
              type="primary"
              link
              icon="delete"
              @click="deleteMenu(scope.row.ID)"
            >
              {{ t('common.delete') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
    <el-drawer
      v-model="dialogFormVisible"
      :size="appStore.drawerSize"
      :before-close="handleClose"
      :show-close="false"
    >
      <template #header>
        <div class="flex justify-between items-center">
          <span class="text-lg">{{ dialogTitle }}</span>
          <div>
            <el-button @click="closeDialog"> {{ t('common.cancel') }} </el-button>
            <el-button type="primary" @click="enterDialog"> {{ t('common.confirm') }} </el-button>
          </div>
        </div>
      </template>

      <warning-bar :title="t('menu.addMenuTip')" />
      
      <!-- 基础信息区域 -->
      <div class="border-b border-gray-200">
        <h3 class="font-semibold text-gray-700 mb-4">{{ t('menu.basicInfo') }}</h3>
        <el-form
          v-if="dialogFormVisible"
          ref="menuForm"
          :inline="true"
          :model="form"
          :rules="rules"
          label-position="top"
        >
          <el-row class="w-full">
            <el-col :span="24">
              <el-form-item :label="t('menu.filePath')" prop="component">
                <components-cascader
                  :component="form.component"
                  @change="fmtComponent"
                />
                <div class="form-tip">
                  <el-icon><InfoFilled /></el-icon>
                  <span>{{ t('menu.componentTip') }}</span>
                  <el-button
                    size="small"
                    type="text"
                    @click="form.component = 'view/routerHolder.vue'"
                  >
                    {{ t('menu.clickSet') }}
                  </el-button>
                </div>
              </el-form-item>
            </el-col>
          </el-row>
          <el-row class="w-full">
            <el-col :span="12">
              <el-form-item :label="t('menu.displayName')" prop="meta.title">
                <el-input 
                  v-model="form.meta.title" 
                  autocomplete="off" 
                  :placeholder="t('menu.enterName')"
                />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item :label="t('menu.routeName')" prop="path">
                <el-input
                  v-model="form.name"
                  autocomplete="off"
                  :placeholder="t('menu.enterRouteName')"
                  @change="changeName"
                />
              </el-form-item>
            </el-col>
          </el-row>
        </el-form>
      </div>
       
      <!-- 路由配置区域 -->
      <div class="border-b border-gray-200">
        <h3 class="font-semibold text-gray-700 mb-4">{{ t('menu.routeConfig') }}</h3>
        <el-form
          :inline="true"
          :model="form"
          :rules="rules"
          label-position="top"
        >
           <el-row class="w-full">
             <el-col :span="12">
               <el-form-item :label="t('menu.parentNode')">
                 <el-cascader
                   v-model="form.parentId"
                   style="width: 100%"
                   :disabled="!isEdit"
                   :options="menuOption"
                   :props="{
                     checkStrictly: true,
                     label: 'title',
                     value: 'ID',
                     disabled: 'disabled',
                     emitPath: false
                   }"
                   :show-all-levels="false"
                   filterable
                   :placeholder="t('menu.selectParent')"
                 />
               </el-form-item>
             </el-col>
             <el-col :span="12">
               <el-form-item prop="path">
                 <template #label>
                  <div class="inline-flex items-center h-4">
                     <span>{{ t('menu.routePath') }}</span>
                     <el-checkbox
                       class="ml-2"
                       v-model="checkFlag"
                       >{{ t('menu.addParams') }}</el-checkbox
                     >
                    </div>
                 </template>
                 <el-input
                   v-model="form.path"
                   :disabled="!checkFlag"
                   autocomplete="off"
                   :placeholder="t('menu.pathTip')"
                 />
               </el-form-item>
             </el-col>
           </el-row>
        </el-form>
      </div>
       
      <!-- 显示设置区域 -->
      <div class="border-b border-gray-200">
        <h3 class="font-semibold text-gray-700 mb-4">{{ t('menu.displaySettings') }}</h3>
        <el-form
          :inline="true"
          :model="form"
          :rules="rules"
          label-position="top"
        >
           <el-row class="w-full">
              <el-col :span="8">
                <el-form-item :label="t('menu.icon')" prop="meta.icon">
                  <icon v-model="form.meta.icon" />
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item :label="t('menu.sortMark')" prop="sort">
                  <el-input 
                    v-model.number="form.sort" 
                    autocomplete="off" 
                    :placeholder="t('menu.enterSort')"
                  />
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item :label="t('menu.hidden')">
                  <el-select
                    v-model="form.hidden"
                    style="width: 100%"
                    :placeholder="t('menu.hidden')"
                  >
                    <el-option :value="false" :label="t('menu.show')" />
                    <el-option :value="true" :label="t('menu.hide')" />
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>
        </el-form>
      </div>
        
      <!-- 高级配置区域 -->
      <div class="border-b border-gray-200">
        <h3 class="font-semibold text-gray-700 mb-4">{{ t('menu.advancedConfig') }}</h3>
        <el-form
          :inline="true"
          :model="form"
          :rules="rules"
          label-position="top"
        >
            <el-row class="w-full">
              <el-col :span="12">
<el-form-item prop="meta.activeName">
                  <template #label>
                    <div class="label-with-tooltip">
                      <span>{{ t('menu.activeMenu') }}</span>
                      <el-tooltip
                        :content="t('menu.activeMenuTip')"
                        placement="top"
                        effect="light"
                      >
                        <el-icon><QuestionFilled /></el-icon>
                      </el-tooltip>
                    </div>
                  </template>
                  <el-input
                    v-model="form.meta.activeName"
                    :placeholder="form.name || t('menu.activeMenu')"
                    autocomplete="off"
                  />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item :label="t('menu.keepAlive')" prop="meta.keepAlive">
                  <el-select
                    v-model="form.meta.keepAlive"
                    style="width: 100%"
                    :placeholder="t('menu.keepAlive')"
                  >
                    <el-option :value="false" :label="t('menu.hide')" />
                    <el-option :value="true" :label="t('menu.show')" />
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>
             <el-row class="w-full">
               <el-col :span="8">
                 <el-form-item :label="t('menu.closeTab')" prop="meta.closeTab">
                   <el-select
                     v-model="form.meta.closeTab"
                     style="width: 100%"
                     :placeholder="t('menu.autoCloseTab')"
                   >
                     <el-option :value="false" :label="t('menu.hide')" />
                     <el-option :value="true" :label="t('menu.show')" />
                   </el-select>
                 </el-form-item>
               </el-col>
               <el-col :span="8">
                 <el-form-item>
                   <template #label>
                     <div class="label-with-tooltip">
                       <span>{{ t('menu.basePage') }}</span>
                       <el-tooltip
                         :content="t('menu.basePageTip')"
                         placement="top"
                         effect="light"
                       >
                         <el-icon><QuestionFilled /></el-icon>
                       </el-tooltip>
                     </div>
                   </template>
                   <el-select
                     v-model="form.meta.defaultMenu"
                     style="width: 100%"
                     :placeholder="t('menu.basePage')"
                   >
                     <el-option :value="false" :label="t('menu.hide')" />
                     <el-option :value="true" :label="t('menu.show')" />
                   </el-select>
                 </el-form-item>
               </el-col>
               <el-col :span="8">
                 <el-form-item>
                   <template #label>
                     <div class="label-with-tooltip">
                       <span>{{ t('menu.transition') }}</span>
                       <el-tooltip
                         :content="t('menu.transitionTip')"
                         placement="top"
                         effect="light"
                       >
                         <el-icon><QuestionFilled /></el-icon>
                       </el-tooltip>
                     </div>
                   </template>
                   <el-select
                     v-model="form.meta.transitionType"
                     style="width: 100%"
                     :placeholder="t('menu.followGlobal')"
                     clearable
                   >
                     <el-option value="fade" :label="t('menu.fadeIn')" />
                     <el-option value="slide" :label="t('menu.slide')" />
                     <el-option value="zoom" :label="t('menu.zoom')" />
                     <el-option value="none" :label="t('menu.noAnimation')" />
                   </el-select>
                 </el-form-item>
               </el-col>
            </el-row>
        </el-form>
      </div>
          
      <!-- 菜单参数配置区域 -->
      <div class="border-b border-gray-200">
        <div class="flex justify-between items-center mb-4">
          <h3 class="font-semibold text-gray-700">{{ t('menu.menuParams') }}</h3>
          <el-button type="primary" size="small" @click="addParameter(form)">
            {{ t('menu.addMenuParam') }}
          </el-button>
        </div>
            <el-table 
              :data="form.parameters" 
              style="width: 100%"
              class="parameter-table"
            >
              <el-table-column
                align="center"
                prop="type"
                :label="t('menu.paramType')"
                width="150"
              >
                <template #default="scope">
                  <el-select 
                    v-model="scope.row.type" 
                    :placeholder="t('common.pleaseSelect')"
                    size="small"
                  >
                    <el-option key="query" value="query" label="query" />
                    <el-option key="params" value="params" label="params" />
                  </el-select>
                </template>
              </el-table-column>
              <el-table-column align="center" prop="key" :label="t('menu.paramKey')" width="150">
                <template #default="scope">
                  <el-input 
                    v-model="scope.row.key" 
                    size="small"
                    :placeholder="t('menu.paramKey')"
                  />
                </template>
              </el-table-column>
              <el-table-column align="center" prop="value" :label="t('menu.paramValue')">
                <template #default="scope">
                  <el-input 
                    v-model="scope.row.value" 
                    size="small"
                    :placeholder="t('menu.paramValue')"
                  />
                </template>
              </el-table-column>
              <el-table-column align="center" :label="t('common.operation')" width="100">
                <template #default="scope">
                  <el-button
                    type="danger"
                    size="small"
                    @click="deleteParameter(form.parameters, scope.$index)"
                  >
                    <el-icon><Delete /></el-icon>
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
      </div>
           
      <!-- 可控按钮配置区域 -->
      <div class="mb-2 mt-2">
        <div class="flex justify-between items-center mb-4">
          <h3 class="font-semibold text-gray-700">{{ t('menu.buttonConfig') }}</h3>
          <div class="flex items-center gap-2">
            <el-button type="primary" size="small" @click="addBtn(form)">
              {{ t('menu.addButton') }}
            </el-button>
            <el-tooltip
              :content="t('menu.addMenuTip')"
              placement="top"
              effect="light"
            >
              <el-icon
                v-if="apiDocsEnabled"
                class="cursor-pointer text-blue-500 hover:text-blue-700"
                @click="toDoc('/swagger/index.html')"
              >
                <QuestionFilled />
              </el-icon>
            </el-tooltip>
          </div>
        </div>
             <el-table 
               :data="form.menuBtn" 
               style="width: 100%"
               class="button-table"
             >
               <el-table-column
                 align="center"
                 prop="name"
                 :label="t('menu.buttonName')"
                 width="150"
               >
                 <template #default="scope">
                   <el-input 
                     v-model="scope.row.name" 
                     size="small"
                     :placeholder="t('menu.buttonName')"
                   />
                 </template>
               </el-table-column>
               <el-table-column align="center" prop="desc" :label="t('menu.remark')">
                 <template #default="scope">
                   <el-input 
                     v-model="scope.row.desc" 
                     size="small"
                     :placeholder="t('menu.remark')"
                   />
                 </template>
               </el-table-column>
               <el-table-column align="center" :label="t('common.operation')" width="100">
                 <template #default="scope">
                   <el-button
                     type="danger"
                     size="small"
                     @click="deleteBtn(form.menuBtn, scope.$index)"
                   >
                     <el-icon><Delete /></el-icon>
                   </el-button>
                 </template>
               </el-table-column>
             </el-table>
       </div>
    </el-drawer>

    <!-- 分配给角色抽屉 -->
    <el-drawer
      v-model="assignRoleDrawerVisible"
      :size="appStore.drawerSize"
      :show-close="false"
      destroy-on-close
    >
      <template #header>
        <div class="flex justify-between items-center">
          <span class="text-lg">{{ t('menu.assignRole') }} - {{ assignMenuRow.meta?.title }}</span>
          <div>
            <el-button @click="assignRoleDrawerVisible = false">{{ t('common.cancel') }}</el-button>
            <el-button type="primary" :loading="assignRoleSubmitting" @click="confirmAssignRole">{{ t('common.confirm') }}</el-button>
          </div>
        </div>
      </template>
      <warning-bar :title="t('menu.assignTip')" />
      <el-tree
        ref="roleTreeRef"
        v-loading="assignRoleLoading"
        :data="authorityTreeData"
        :props="{ label: 'authorityName', children: 'children', disabled: isRoleDisabled }"
        node-key="authorityId"
        show-checkbox
        check-strictly
        default-expand-all
      />
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
  import {
    updateBaseMenu,
    getMenuList,
    addBaseMenu,
    deleteBaseMenu,
    getBaseMenuById,
    getMenuRoles,
    setMenuRoles
  } from '@/api/menu'
  import { getAuthorityList } from '@/api/authority'
  import icon from '@/view/superAdmin/menu/icon.vue'
  import WarningBar from '@/components/warningBar/warningBar.vue'
  import { canRemoveAuthorityBtnApi } from '@/api/authorityBtn'
  import { reactive, ref, nextTick, computed } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import type { FormInstance } from 'element-plus'
  import { QuestionFilled, InfoFilled, Delete } from '@element-plus/icons-vue'
  import { apiDocsEnabled, toDoc } from '@/utils/doc'
  import { toLowerCase } from '@/utils/stringFun'
  import ComponentsCascader from '@/view/superAdmin/menu/components/components-cascader.vue'

  import { useI18n } from 'vue-i18n'
  import pathInfo from '@/pathInfo.json'
  import { useAppStore } from '@/pinia'
  import type { AuthorityTreeNode } from '@/types/authority'
  import type { MenuMeta } from '@/types/menu'

  const appStore = useAppStore()

  interface MenuParameter {
    type: string
    key: string
    value: string
  }

  interface MenuButton {
    ID?: number
    name: string
    desc: string
  }

  interface EditableMenu {
    ID: number
    path: string
    name: string
    hidden: boolean
    parentId: number
    component: string
    meta: MenuMeta & { icon: string }
    parameters: MenuParameter[]
    menuBtn: MenuButton[]
    [key: string]: unknown
  }

  interface MenuRow {
    ID: number
    meta: MenuMeta & { title: string }
    children?: MenuRow[]
    [key: string]: unknown
  }

  interface MenuOption {
    ID: number
    title: string
    disabled?: boolean
    children?: MenuOption[]
  }

  interface RoleTree {
    setCheckedKeys(_keys: number[]): void
    getCheckedKeys(_leafOnly?: boolean): number[]
    getHalfCheckedKeys(): number[]
  }

  defineOptions({
    name: 'Menus'
  })

  const { t } = useI18n()

  const rules = reactive({
    path: [{ required: true, message: () => t('menu.routeName') + t('common.required'), trigger: 'blur' }],
    component: [{ required: true, message: () => t('menu.filePath') + t('common.required'), trigger: 'blur' }],
    'meta.title': [
      { required: true, message: () => t('menu.displayName') + t('common.required'), trigger: 'blur' }
    ]
  })

  const tableData = ref<MenuRow[]>([])
  // 查询
  const getTableData = async () => {
    const table = await getMenuList()
    if (table.code === 0) {
      tableData.value = table.data as unknown as MenuRow[]
    }
  }

  getTableData()

  // 新增参数
  const addParameter = (menu: EditableMenu) => {
    menu.parameters.push({
      type: 'query',
      key: '',
      value: ''
    })
  }

  const fmtComponent = (component: string) => {
    form.value.component = component.replace(/\\/g, '/')
    const componentName = (pathInfo as Record<string, string>)['/src/' + component]
    form.value.name = toLowerCase(componentName)
    form.value.path = form.value.name
  }

  // 删除参数
  const deleteParameter = (parameters: MenuParameter[], index: number) => {
    parameters.splice(index, 1)
  }

  // 新增可控按钮
  const addBtn = (menu: EditableMenu) => {
    menu.menuBtn.push({
      name: '',
      desc: ''
    })
  }
  // 删除可控按钮
  const deleteBtn = async (btns: MenuButton[], index: number) => {
    const btn = btns[index]
    if (btn.ID === 0) {
      btns.splice(index, 1)
      return
    }
    const res = await canRemoveAuthorityBtnApi({ id: btn.ID })
    if (res.code === 0) {
      btns.splice(index, 1)
    }
  }

  const form = ref<EditableMenu>({
    ID: 0,
    path: '',
    name: '',
    hidden: false,
    parentId: 0,
    component: '',
    meta: {
      activeName: '',
      title: '',
      icon: '',
      defaultMenu: false,
      closeTab: false,
      keepAlive: false
    },
    parameters: [],
    menuBtn: []
  })
  const changeName = () => {
    form.value.path = form.value.name
  }

  const handleClose = (done: () => void) => {
    initForm()
    done()
  }
  // 删除菜单
  const deleteMenu = (ID: number) => {
    ElMessageBox.confirm(
      t('menu.deleteWarning'),
      t('common.tip'),
      {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'warning'
      }
    )
      .then(async () => {
        const res = await deleteBaseMenu({ ID })
        if (res.code === 0) {
          ElMessage({
            type: 'success',
            message: t('menu.deleteSuccess')
          })

          getTableData()
        }
      })
      .catch(() => {
        ElMessage({
          type: 'info',
          message: t('menu.cancelDelete')
        })
      })
  }
  // 初始化弹窗内表格方法
  const menuForm = ref<FormInstance>()
  const checkFlag = ref(false)
  const initForm = () => {
    checkFlag.value = false
    menuForm.value?.resetFields()
    form.value = {
      ID: 0,
      path: '',
      name: '',
      hidden: false,
      parentId: 0,
      component: '',
      meta: {
        title: '',
        icon: '',
        defaultMenu: false,
        closeTab: false,
        keepAlive: false
      },
      parameters: [],
      menuBtn: []
    }
  }
  // 关闭弹窗

  const dialogFormVisible = ref(false)
  const closeDialog = () => {
    initForm()
    dialogFormVisible.value = false
  }
  // 添加menu
  const enterDialog = async () => {
    menuForm.value?.validate(async (valid: boolean) => {
      if (valid) {
        let res
        if (isEdit.value) {
          res = await updateBaseMenu(form.value)
        } else {
          res = await addBaseMenu(form.value)
        }
        if (res.code === 0) {
          ElMessage({
            type: 'success',
            message: isEdit.value ? t('menu.editSuccess') : t('menu.addSuccess')
          })
          getTableData()
        }
        initForm()
        dialogFormVisible.value = false
      }
    })
  }

  const menuOption = ref<MenuOption[]>([
    {
      ID: 0,
      title: t('menu.rootMenu')
    }
  ])
  const setOptions = () => {
    menuOption.value = [
      {
        ID: 0,
        title: t('menu.rootDir')
      }
    ]
    setMenuOptions(tableData.value, menuOption.value, false)
  }
  const setMenuOptions = (
    menuData: MenuRow[],
    optionsData: MenuOption[],
    disabled: boolean
  ) => {
    menuData.forEach((item) => {
        if (item.children && item.children.length) {
          const option: MenuOption = {
            title: item.meta.title,
            ID: item.ID,
            disabled: disabled || item.ID === form.value.ID,
            children: []
          }
          setMenuOptions(
            item.children,
            option.children ?? [],
            disabled || item.ID === form.value.ID
          )
          optionsData.push(option)
        } else {
          const option: MenuOption = {
            title: item.meta.title,
            ID: item.ID,
            disabled: disabled || item.ID === form.value.ID
          }
          optionsData.push(option)
        }
    })
  }

  // 添加菜单方法，id为 0则为添加根菜单
  const isEdit = ref(false)
  const dialogTitle = computed(() => isEdit.value ? t('menu.editMenu') : t('menu.addMenu'))
  const addMenu = (id: number) => {
    form.value.parentId = id
    isEdit.value = false
    setOptions()
    dialogFormVisible.value = true
  }
  // 修改菜单方法
  const editMenu = async (id: number) => {
    const res = await getBaseMenuById({ id })
    form.value = res.data.menu as unknown as EditableMenu
    isEdit.value = true
    setOptions()
    dialogFormVisible.value = true
  }

  // 分配给角色
  const assignRoleDrawerVisible = ref(false)
  const assignMenuRow = ref<MenuRow>({ ID: 0, meta: { title: '' } })
  const authorityTreeData = ref<AuthorityTreeNode[]>([])
  const assignRoleLoading = ref(false)
  const assignRoleSubmitting = ref(false)
  const roleTreeRef = ref<RoleTree>()
  const defaultRouterAuthorityIds = ref(new Set<number | string>())

  const isRoleDisabled = (data: AuthorityTreeNode) => {
    return defaultRouterAuthorityIds.value.has(data.authorityId)
  }

  const openAssignRoleDrawer = async (row: MenuRow) => {
    assignMenuRow.value = row
    defaultRouterAuthorityIds.value = new Set()
    assignRoleDrawerVisible.value = true
    assignRoleLoading.value = true
    // 并行加载角色树和当前菜单已分配的角色
    const [authRes, rolesRes] = await Promise.all([
      getAuthorityList(),
      getMenuRoles(row.ID)
    ])
    if (authRes.code === 0) {
      authorityTreeData.value = authRes.data
    }
    if (rolesRes.code === 0 && rolesRes.data) {
      if (rolesRes.data.defaultRouterAuthorityIds) {
        defaultRouterAuthorityIds.value = new Set(rolesRes.data.defaultRouterAuthorityIds)
      }
      nextTick(() => {
        roleTreeRef.value?.setCheckedKeys(rolesRes.data.authorityIds || [])
      })
    }
    assignRoleLoading.value = false
  }

  const confirmAssignRole = async () => {
    const menuId = assignMenuRow.value?.ID
    if (menuId === undefined) {
      return
    }

    assignRoleSubmitting.value = true
    try {
      const checkedKeys = roleTreeRef.value?.getCheckedKeys(false) || []
      const halfCheckedKeys = roleTreeRef.value?.getHalfCheckedKeys() || []
      const authorityIds = [...checkedKeys, ...halfCheckedKeys]
      const res = await setMenuRoles({
        menuId,
        authorityIds
      })
      if (res.code === 0) {
        ElMessage({ type: 'success', message: t('menu.assignSuccess') })
        assignRoleDrawerVisible.value = false
      }
    } catch {
      ElMessage({ type: 'error', message: t('menu.assignFailed') })
    }
    assignRoleSubmitting.value = false
  }
</script>

<style scoped lang="scss">
  .warning {
    color: #dc143c;
  }
  .icon-column {
    display: flex;
    align-items: center;
    .el-icon {
      margin-right: 8px;
    }
  }


  
  .form-tip {
    margin-top: 8px;
    font-size: 12px;
    color: #909399;
    display: flex;
    align-items: center;
    gap: 8px;
    
    .el-icon {
      color: #409eff;
    }
  }
  
  .label-with-tooltip {
    display: flex;
    align-items: center;
    gap: 6px;
    
    .el-icon {
      color: #909399;
      cursor: help;
      
      &:hover {
        color: #409eff;
      }
    }
  }
  
  .parameter-table,
  .button-table {
    border: 1px solid #ebeef5;
    border-radius: 6px;
    
    :deep(.el-table__header) {
      background-color: #fafafa;
    }
    
    :deep(.el-table__body) {
      .el-table__row {
        &:hover {
          background-color: #f5f7fa;
        }
      }
    }
  }
</style>
