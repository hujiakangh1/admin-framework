<template>
  <div>
    <div class="sticky top-0.5 z-10 flex space-x-2">
      <el-input
        v-model="filterTextName"
        class="flex-1"
        placeholder="筛选名字"
      />
      <el-input
        v-model="filterTextPath"
        class="flex-1"
        placeholder="筛选路径"
      />
      <el-button
        class="float-right"
        type="primary"
        :loading="saving"
        @click="authApiEnter"
        >确 定</el-button
      >
    </div>
    <div class="tree-content">
      <el-scrollbar>
        <el-tree
          ref="apiTree"
          :data="apiTreeData"
          :default-checked-keys="apiTreeIds"
          :props="apiDefaultProps"
          default-expand-all
          highlight-current
          node-key="onlyId"
          show-checkbox
          :filter-node-method="filterNode"
          @check="nodeChange"
        >
          <template #default="{ _, data }">
            <div class="flex items-center justify-between w-full pr-1">
              <span>{{ data.description }} </span>
              <el-tooltip :content="data.path">
                <span
                  class="max-w-[240px] break-all overflow-ellipsis overflow-hidden"
                  >{{ data.path }}</span
                >
              </el-tooltip>
            </div>
          </template>
        </el-tree>
      </el-scrollbar>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { getAllApis } from '@/api/api'
  import { UpdateCasbin, getPolicyPathByAuthorityId } from '@/api/casbin'
  import { ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { ApiResponse } from '@/types/api'

  defineOptions({
    name: 'Apis'
  })

  interface AuthorityRow {
    authorityId: number | string
    [key: string]: unknown
  }

  interface ApiItem {
    ID?: number | string
    apiGroup: string
    description: string
    path: string
    method: string
    onlyId?: string
  }

  interface ApiGroup {
    ID: string
    description: string
    children: ApiItem[]
  }

  interface ApiTree {
    getCheckedNodes(_leafOnly?: boolean): ApiItem[]
    setCheckedKeys(_keys: string[]): void
    filter(_value: string): void
  }

  const props = defineProps<{ row: AuthorityRow }>()

  const apiDefaultProps = ref({
    children: 'children',
    label: 'description'
  })
  const filterTextName = ref('')
  const filterTextPath = ref('')
  const apiTreeData = ref<ApiGroup[]>([])
  const apiTreeIds = ref<string[]>([])
  const activeUserId = ref<number | string>('')
  const init = async () => {
    const res2 = await getAllApis()
    const apis = res2.data.apis ?? []

    apiTreeData.value = buildApiTree(apis)
    const res = await getPolicyPathByAuthorityId({
      authorityId: props.row.authorityId
    })
    activeUserId.value = props.row.authorityId
    apiTreeIds.value = []
    res.data.paths &&
      res.data.paths.forEach((item: { path: string; method: string }) => {
        apiTreeIds.value.push('p:' + item.path + 'm:' + item.method)
      })
  }

  init()

  const needConfirm = ref(false)
  const saving = ref(false)
  const nodeChange = () => {
    needConfirm.value = true
  }
  // 放弃未保存的勾选，恢复到上次保存的状态
  const reset = () => {
    apiTree.value?.setCheckedKeys(apiTreeIds.value)
    needConfirm.value = false
  }

  // 创建api树方法
  const buildApiTree = (apis: ApiItem[]) => {
    const apiObj: Record<string, ApiItem[]> = {}
    apis.forEach((item) => {
      item.onlyId = 'p:' + item.path + 'm:' + item.method
      if (Object.prototype.hasOwnProperty.call(apiObj, item.apiGroup)) {
        apiObj[item.apiGroup].push(item)
      } else {
        Object.assign(apiObj, { [item.apiGroup]: [item] })
      }
    })
    const apiTree: ApiGroup[] = []
    for (const key in apiObj) {
      const treeNode = {
        ID: key,
        description: key + '组',
        children: apiObj[key]
      }
      apiTree.push(treeNode)
    }
    return apiTree
  }

  // 关联关系确定
  const apiTree = ref<ApiTree>()
  const authApiEnter = async (): Promise<boolean> => {
    if (saving.value) return false
    const checkArr = apiTree.value?.getCheckedNodes(true) ?? []
    const casbinInfos = checkArr.map((item) => ({
      path: item.path,
      method: item.method
    }))
    saving.value = true
    try {
      const res = (await UpdateCasbin({
        authorityId: activeUserId.value,
        casbinInfos
      })) as unknown as ApiResponse
      if (res.code !== 0) return false
      apiTreeIds.value = checkArr.map((item) => item.onlyId ?? '')
      needConfirm.value = false
      ElMessage({ type: 'success', message: 'api设置成功' })
      return true
    } catch {
      return false
    } finally {
      saving.value = false
    }
  }

  defineExpose({
    needConfirm,
    save: authApiEnter,
    reset
  })

  const filterNode = (value: string, data: ApiItem | ApiGroup) => {
    if (!filterTextName.value && !filterTextPath.value) return true
    let matchesName, matchesPath
    if (!filterTextName.value) {
      matchesName = true
    } else {
      matchesName =
        data.description && data.description.includes(filterTextName.value)
    }
    if (!filterTextPath.value) {
      matchesPath = true
    } else {
      matchesPath = 'path' in data && data.path.includes(filterTextPath.value)
    }
    return matchesName && matchesPath
  }
  watch([filterTextName, filterTextPath], () => {
    apiTree.value?.filter('')
  })
</script>
