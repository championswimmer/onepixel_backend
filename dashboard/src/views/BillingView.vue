<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useAuth } from '../composables/useAuth'
import { getPlans, createCheckoutSession, createPortalSession } from '../api/billing'
import type { PlanOption } from '../types'
import { DEFAULT_PLANS_RESPONSE } from '../utils/billing'
import PlanStatusCard from '../components/PlanStatusCard.vue'
import PlanCards from '../components/PlanCards.vue'

const route = useRoute()
const { user, tier, subscriptionStatus, hasBillingAccount, refreshUser } = useAuth()

const plans = ref<PlanOption[]>(DEFAULT_PLANS_RESPONSE.plans)
const trialDays = ref(DEFAULT_PLANS_RESPONSE.trial_period_days)
const selectedPlan = ref('pro_yearly')
const loading = ref(false)
const error = ref('')

const isCanceledCheckout = computed(() => route.query.canceled === 'true')

const hasActiveSubscription = computed(() => {
  if (!hasBillingAccount.value) return false
  return ['active', 'trialing', 'past_due', 'unpaid', 'paused'].includes(subscriptionStatus.value)
})

onMounted(async () => {
  await Promise.all([
    refreshUser().catch(() => null),
    getPlans()
      .then((res) => {
        if (res.plans && res.plans.length > 0) {
          plans.value = res.plans
          trialDays.value = res.trial_period_days || DEFAULT_PLANS_RESPONSE.trial_period_days
        }
      })
      .catch(() => null),
  ])

  if ((tier.value === 'pro' || tier.value === 'trial') && plans.value.some((p) => p.key === 'max_yearly')) {
    selectedPlan.value = 'max_yearly'
  } else if (!plans.value.some((p) => p.key === selectedPlan.value) && plans.value.length > 0) {
    selectedPlan.value = plans.value[0].key
  }
})

async function handleCheckout() {
  error.value = ''
  loading.value = true
  try {
    const res = await createCheckoutSession(selectedPlan.value)
    window.location.href = res.url
  } catch (e: any) {
    error.value = e.message || 'Failed to start Stripe Checkout'
  } finally {
    loading.value = false
  }
}

async function handlePortal() {
  error.value = ''
  loading.value = true
  try {
    const res = await createPortalSession()
    window.location.href = res.url
  } catch (e: any) {
    error.value = e.message || 'Failed to open Stripe Billing Portal'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div>
    <div class="d-flex justify-content-between align-items-center mb-4">
      <h4 class="mb-0">Billing & Plans</h4>
      <router-link to="/" class="btn btn-outline-secondary btn-sm">
        ← Back to Dashboard
      </router-link>
    </div>

    <div v-if="isCanceledCheckout" class="alert alert-warning mb-4" role="alert">
      <i class="bi bi-info-circle me-2"></i>
      Checkout was canceled. No charges were made — you can choose a plan below whenever you are ready.
    </div>

    <PlanStatusCard v-if="user" :show-upgrade-button="false" />

    <div class="card">
      <div class="card-body">
        <h5 class="card-title mb-1">Compare Plans</h5>
        <p class="text-body-secondary small mb-4">
          Both plans start with a {{ trialDays }}-day free trial (card required on file; cancel anytime before renewal).
        </p>

        <div v-if="error" class="alert alert-danger py-2 mb-3" role="alert">
          {{ error }}
        </div>

        <PlanCards
          v-model="selectedPlan"
          :plans="plans"
          :trial-days="trialDays"
          :current-tier="tier"
          :disabled="hasActiveSubscription"
        />

        <div class="d-flex flex-wrap gap-2 mt-4">
          <button
            v-if="hasActiveSubscription"
            type="button"
            class="btn btn-dark"
            :disabled="loading"
            @click="handlePortal"
          >
            <span v-if="loading" class="spinner-border spinner-border-sm me-1" role="status"></span>
            <i v-else class="bi bi-box-arrow-up-right me-1"></i>
            Manage Existing Subscription
          </button>

          <template v-else>
            <button
              type="button"
              class="btn btn-dark"
              :disabled="loading"
              @click="handleCheckout"
            >
              <span v-if="loading" class="spinner-border spinner-border-sm me-1" role="status"></span>
              <i v-else class="bi bi-credit-card me-1"></i>
              Continue to Stripe Checkout
            </button>

            <button
              v-if="hasBillingAccount"
              type="button"
              class="btn btn-outline-secondary"
              :disabled="loading"
              @click="handlePortal"
            >
              <i class="bi bi-box-arrow-up-right me-1"></i>
              Manage Existing Subscription
            </button>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>
