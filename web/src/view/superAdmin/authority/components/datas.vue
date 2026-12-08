<template>
  <div>
    <warning-bar
      title="此功能仅用于创建角色和角色的 many2many 关系表，具体使用还须结合自己的业务实现。"
    />
    <div class="sticky top-0.5 z-10 my-4">
      <el-button class="float-left" type="primary" @click="all">全选</el-button>
      <el-button class="float-left" type="primary" @click="self"
        >本角色</el-button
      >
      <el-button class="float-left" type="primary" @click="selfAndChildren"
        >本角色及子角色</el-button
      >
      <el-button
        class="float-right"
        type="primary"
        :loading="saving"
        @click="authDataEnter"
        >确 定</el-button
      >
    </div>
    <div class="clear-both pt-4">
      <el-checkbox-group v-model="dataAuthorityId" @change="selectAuthority">
        <el-checkbox
          v-for="(item, key) in authoritys"
          :key="key"
          :value="item"
          >{{ item.authorityName }}</el-checkbox
        >
      </el-checkbox-group>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { setDataAuthority } from '@/api/authority'
  import WarningBar from '@/components/warningBar/warningBar.vue'
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { AuthorityTreeNode } from '@/types/authority'

  defineOptions({
    name: 'Datas'
  })

  interface DataAuthority extends AuthorityTreeNode {
    dataAuthorityId?: Array<{ authorityId: number | string }>
  }

  interface AuthorityOption {
    authorityId: number | string
    authorityName: string
  }

  const props = withDefaults(
    defineProps<{ row: DataAuthority; authority: AuthorityTreeNode[] }>(),
    { authority: () => [] }
  )

  const authoritys = ref<AuthorityOption[]>([])
  const needConfirm = ref(false)
  const saving = ref(false)
  // 上次保存的资源权限，用于放弃修改时恢复
  const savedDataAuthorityId = ref<AuthorityOption[]>([])
  //   平铺角色
  const roundAuthority = (authorityData: AuthorityTreeNode[]) => {
    authorityData.forEach((item) => {
      const obj: AuthorityOption = {
        authorityId: item.authorityId,
        authorityName: item.authorityName
      }
      authoritys.value.push(obj)
      if (item.children && item.children.length) {
        roundAuthority(item.children)
      }
    })
  }

  const dataAuthorityId = ref<AuthorityOption[]>([])
  const init = () => {
    roundAuthority(props.authority)
    props.row.dataAuthorityId &&
      props.row.dataAuthorityId.forEach((item) => {
        const authority = authoritys.value.find(
          (option) => option.authorityId === item.authorityId
        )
        if (authority) {
          dataAuthorityId.value.push(authority)
        }
      })
    savedDataAuthorityId.value = [...dataAuthorityId.value]
  }

  init()

  // 放弃未保存的修改，恢复到上次保存的状态
  const reset = () => {
    dataAuthorityId.value = [...savedDataAuthorityId.value]
    emit('changeRow', 'dataAuthorityId', dataAuthorityId.value)
    needConfirm.value = false
  }

  const emit = defineEmits<{
    changeRow: [key: 'dataAuthorityId', value: AuthorityOption[]]
  }>()
  const all = () => {
    dataAuthorityId.value = [...authoritys.value]
    emit('changeRow', 'dataAuthorityId', dataAuthorityId.value)
    needConfirm.value = true
  }
  const self = () => {
    dataAuthorityId.value = authoritys.value.filter(
      (item) => item.authorityId === props.row.authorityId
    )
    emit('changeRow', 'dataAuthorityId', dataAuthorityId.value)
    needConfirm.value = true
  }
  const selfAndChildren = () => {
    const arrBox: Array<number | string> = []
    getChildrenId(props.row, arrBox)
    dataAuthorityId.value = authoritys.value.filter(
      (item) => arrBox.indexOf(item.authorityId) > -1
    )
    emit('changeRow', 'dataAuthorityId', dataAuthorityId.value)
    needConfirm.value = true
  }
  const getChildrenId = (
    row: AuthorityTreeNode,
    ids: Array<number | string>
  ) => {
    ids.push(row.authorityId)
    row.children &&
      row.children.forEach((item) => {
        getChildrenId(item, ids)
      })
  }
  // 提交
  const authDataEnter = async (): Promise<boolean> => {
    if (saving.value) return false
    saving.value = true
    try {
      const res = await setDataAuthority(props.row)
      if (res.code !== 0) return false
      savedDataAuthorityId.value = [...dataAuthorityId.value]
      needConfirm.value = false
      ElMessage({ type: 'success', message: '资源设置成功' })
      return true
    } catch {
      return false
    } finally {
      saving.value = false
    }
  }

  //   选择
  const selectAuthority = () => {
    dataAuthorityId.value = dataAuthorityId.value.filter((item) => item)
    emit('changeRow', 'dataAuthorityId', dataAuthorityId.value)
    needConfirm.value = true
  }

  defineExpose({
    save: authDataEnter,
    reset,
    needConfirm
  })
</script>
