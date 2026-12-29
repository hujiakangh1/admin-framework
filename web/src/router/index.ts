import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw
} from 'vue-router'
import { legacyHashUrl } from '@/utils/legacyHashUrl'

export const staticRoutes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('@/view/public/layout/index.vue'),
    meta: { public: true },
    children: [
      {
        path: '',
        name: 'PublicHome',
        meta: { public: true, title: '金蝶云星空 ERP 工程师' },
        component: () => import('@/view/public/home/index.vue')
      },
      {
        path: 'articles',
        name: 'PublicArticles',
        meta: { public: true, title: '技术文章' },
        component: () => import('@/view/public/articles/index.vue')
      },
      {
        path: 'articles/:slug',
        name: 'PublicArticleDetail',
        meta: { public: true, title: '技术文章' },
        component: () => import('@/view/public/articles/detail.vue')
      },
      {
        path: 'cases',
        name: 'PublicCases',
        meta: { public: true, title: '项目案例' },
        component: () => import('@/view/public/cases/index.vue')
      },
      {
        path: 'cases/:slug',
        name: 'PublicCaseDetail',
        meta: { public: true, title: '项目案例' },
        component: () => import('@/view/public/cases/detail.vue')
      },
      {
        path: 'certifications',
        name: 'PublicCertifications',
        meta: { public: true, title: '认证资质' },
        component: () => import('@/view/public/certifications/index.vue')
      },
      {
        path: 'projects',
        name: 'PublicProjects',
        meta: { public: true, title: '开源项目' },
        component: () => import('@/view/public/projects/index.vue')
      },
      {
        path: 'about',
        name: 'PublicAbout',
        meta: { public: true, title: '关于我' },
        component: () => import('@/view/public/about/index.vue')
      }
    ]
  },
  {
    path: '/init',
    name: 'Init',
    component: () => import('@/view/init/index.vue')
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/view/login/index.vue')
  },
  {
    path: '/scanUpload',
    name: 'ScanUpload',
    meta: {
      title: '扫码上传',
      client: true
    },
    component: () => import('@/view/example/upload/scanUpload.vue')
  },
  {
    // Opened from Feishu, with its own sign-in instead of the admin one.
    path: '/timesheet',
    name: 'RdTimesheet',
    meta: { public: true, title: '研发工时' },
    component: () => import('@/view/rd/mobile/index.vue')
  },
  {
    path: '/admin',
    name: 'AdminEntry',
    meta: { title: '内容管理', adminEntry: true },
    component: () => import('@/view/admin-entry.vue')
  },
  {
    path: '/layout/404',
    name: 'AdminNotFound',
    meta: { title: '后台页面不存在' },
    component: () => import('@/view/error/index.vue')
  },
  {
    path: '/layout/:pathMatch(.*)*',
    name: 'AdminLayoutFallback',
    meta: { title: '后台管理' },
    component: () => import('@/view/admin-entry.vue')
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'PublicNotFound',
    meta: { public: true, title: '页面不存在' },
    component: () => import('@/view/public/not-found.vue')
  }
]

// createWebHistory reads the address as it is created, so clean up old
// `/#/...` links first; replaceState keeps the history length unchanged.
const legacyPath = legacyHashUrl(window.location)
if (legacyPath)
  window.history.replaceState(window.history.state, '', legacyPath)

const router = createRouter({
  history: createWebHistory(),
  routes: staticRoutes
})

export default router
