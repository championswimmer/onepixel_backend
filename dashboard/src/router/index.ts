import { createRouter, createWebHashHistory } from 'vue-router'
import { useAuth } from '../composables/useAuth'

import LoginView from '../views/LoginView.vue'
import SignupView from '../views/SignupView.vue'
import DashboardView from '../views/DashboardView.vue'
import UrlsListView from '../views/UrlsListView.vue'
import CreateUrlView from '../views/CreateUrlView.vue'
import UrlDetailView from '../views/UrlDetailView.vue'
import AccountView from '../views/AccountView.vue'
import CreateGroupView from '../views/CreateGroupView.vue'
import BillingView from '../views/BillingView.vue'
import BillingSuccessView from '../views/BillingSuccessView.vue'

const routes = [
  {
    path: '/login',
    name: 'login',
    component: LoginView,
    meta: { public: true },
  },
  {
    path: '/signup',
    name: 'signup',
    component: SignupView,
    meta: { public: true },
  },
  {
    path: '/',
    name: 'dashboard',
    component: DashboardView,
  },
  {
    path: '/urls',
    name: 'urls',
    component: UrlsListView,
  },
  {
    path: '/urls/new',
    name: 'create-url',
    component: CreateUrlView,
  },
  {
    path: '/urls/:shortcode',
    name: 'url-detail',
    component: UrlDetailView,
    props: true,
  },
  {
    path: '/urls/:group/:shortcode',
    name: 'grouped-url-detail',
    component: UrlDetailView,
    props: true,
  },
  {
    path: '/groups/new',
    name: 'create-group',
    component: CreateGroupView,
    meta: { requiresGroups: true },
  },
  {
    path: '/account',
    name: 'account',
    component: AccountView,
  },
  {
    path: '/billing',
    name: 'billing',
    component: BillingView,
  },
  {
    path: '/billing/success',
    name: 'billing-success',
    component: BillingSuccessView,
  },
]

const router = createRouter({
  history: createWebHashHistory(),
  routes,
})

router.beforeEach((to) => {
  const { isAuthenticated, isAdmin, canUseGroups } = useAuth()
  if (!to.meta.public && !isAuthenticated.value) {
    return { name: 'login' }
  }
  if ((to.name === 'login' || to.name === 'signup') && isAuthenticated.value) {
    return { name: 'dashboard' }
  }
  if (to.meta.requiresGroups && !canUseGroups.value && !isAdmin.value) {
    return { name: 'dashboard' }
  }
})

export default router
