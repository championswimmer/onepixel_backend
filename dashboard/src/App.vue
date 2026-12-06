<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import NavBar from './components/NavBar.vue'
import { useAuth } from './composables/useAuth'
import { createPortalSession } from './api/billing'

const route = useRoute()
const {
  user,
  isAuthenticated,
  isPastDue,
  isReadOnly,
  hasBillingAccount,
  refreshUser,
} = useAuth()

const portalLoading = ref(false)

onMounted(() => {
  if (isAuthenticated.value) {
    refreshUser().catch(() => null)
  }
})

const hideBannerRoutes = new Set(['login', 'signup', 'billing', 'billing-success'])

const showGlobalBanner = computed(() => {
  if (!isAuthenticated.value || !user.value) return false
  if (typeof route.name === 'string' && hideBannerRoutes.has(route.name)) return false
  return isPastDue.value || isReadOnly.value
})

async function openPortal() {
  portalLoading.value = true
  try {
    const res = await createPortalSession()
    window.location.href = res.url
  } finally {
    portalLoading.value = false
  }
}
</script>

<template>
  <NavBar />
  <main class="container pb-4">
    <div
      v-if="showGlobalBanner"
      class="alert d-flex flex-wrap justify-content-between align-items-center gap-2 mb-4"
      :class="isPastDue ? 'alert-danger' : 'alert-warning'"
      role="alert"
    >
      <div>
        <i class="bi bi-exclamation-triangle-fill me-2"></i>
        <span v-if="isPastDue">
          Your subscription payment is past due. Please update your payment method to keep creating links.
        </span>
        <span v-else>
          Your account is currently in read-only mode. Start a 1-month free trial or subscribe to create new links.
        </span>
      </div>

      <div class="d-flex gap-2">
        <button
          v-if="isPastDue && hasBillingAccount"
          type="button"
          class="btn btn-sm btn-danger"
          :disabled="portalLoading"
          @click="openPortal"
        >
          {{ portalLoading ? 'Opening...' : 'Update Payment Method' }}
        </button>
        <router-link to="/billing" class="btn btn-sm btn-dark">
          {{ isPastDue ? 'View Billing' : 'Start Free Trial / Subscribe' }}
        </router-link>
      </div>
    </div>

    <router-view />
  </main>
</template>
