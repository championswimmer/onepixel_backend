<script setup lang="ts">
import { ref, computed } from 'vue'
import { useAuth } from '../composables/useAuth'
import { createPortalSession } from '../api/billing'
import {
  getTierBadge,
  getSubscriptionStatusBadge,
  formatDate,
  formatLimitsSummary,
  getRiskWarningMessage,
} from '../utils/billing'

const props = withDefaults(
  defineProps<{
    title?: string
    showUpgradeButton?: boolean
    portalLabel?: string
    subscribeLabel?: string
  }>(),
  {
    title: 'Account & Plan Status',
    showUpgradeButton: true,
    portalLabel: 'Manage Billing & Subscription',
    subscribeLabel: 'Start 1-Month Free Trial',
  }
)

const {
  user,
  tier,
  subscriptionStatus,
  hasPaymentMethod,
  hasBillingAccount,
  billingRiskFlag,
  canCreateUrls,
  canUseGroups,
  isPastDue,
  limits,
} = useAuth()

const portalLoading = ref(false)
const portalError = ref('')

const tierBadge = computed(() => getTierBadge(tier.value, canCreateUrls.value))
const statusBadge = computed(() => getSubscriptionStatusBadge(subscriptionStatus.value))
const limitsSummary = computed(() =>
  formatLimitsSummary(limits.value, canCreateUrls.value, canUseGroups.value)
)
const riskWarning = computed(() => getRiskWarningMessage(isPastDue.value, billingRiskFlag.value))
const trialEndsFormatted = computed(() => formatDate(user.value?.trial_ends_at))
const periodEndFormatted = computed(() => formatDate(user.value?.current_period_end))

const keyDateMessage = computed(() => {
  if (subscriptionStatus.value === 'trialing' && trialEndsFormatted.value) {
    if (user.value?.cancel_at_period_end) {
      return `Trial ends on ${trialEndsFormatted.value} (scheduled to cancel).`
    }
    return `Free trial ends on ${trialEndsFormatted.value}.`
  }
  if (periodEndFormatted.value) {
    if (user.value?.cancel_at_period_end) {
      return `Subscription cancels on ${periodEndFormatted.value}.`
    }
    return `Next renewal on ${periodEndFormatted.value}.`
  }
  if (!canCreateUrls.value) {
    return 'Read-only mode: existing short links still redirect, but creating new links or groups requires a trial or subscription.'
  }
  return 'Subscription active.'
})

async function openPortal() {
  portalError.value = ''
  portalLoading.value = true
  try {
    const res = await createPortalSession()
    window.location.href = res.url
  } catch (e: any) {
    portalError.value = e.message || 'Failed to open billing portal'
  } finally {
    portalLoading.value = false
  }
}
</script>

<template>
  <div class="card mb-4">
    <div class="card-body">
      <div class="d-flex flex-wrap justify-content-between align-items-start gap-2 mb-3">
        <div>
          <h6 class="card-subtitle text-body-secondary mb-2">{{ props.title }}</h6>
          <div class="d-flex flex-wrap align-items-center gap-2">
            <span class="badge fs-6" :class="tierBadge.badgeClass">{{ tierBadge.label }}</span>
            <span class="badge" :class="statusBadge.badgeClass">{{ statusBadge.label }}</span>
            <span
              class="badge"
              :class="
                hasPaymentMethod
                  ? 'bg-body-secondary text-body border'
                  : 'bg-body-tertiary text-body-secondary border'
              "
            >
              <i
                class="bi me-1"
                :class="hasPaymentMethod ? 'bi-credit-card-2-front' : 'bi-credit-card'"
              ></i>
              {{ hasPaymentMethod ? 'Card on file' : 'No card on file' }}
            </span>
          </div>
        </div>

        <div class="d-flex flex-wrap gap-2">
          <router-link
            v-if="!canCreateUrls"
            to="/billing"
            class="btn btn-dark btn-sm"
          >
            <i class="bi bi-stars me-1"></i> {{ props.subscribeLabel }}
          </router-link>

          <button
            v-if="hasBillingAccount"
            type="button"
            class="btn btn-outline-dark btn-sm"
            :disabled="portalLoading"
            @click="openPortal"
          >
            <span
              v-if="portalLoading"
              class="spinner-border spinner-border-sm me-1"
              role="status"
            ></span>
            <i v-else class="bi bi-box-arrow-up-right me-1"></i>
            {{ props.portalLabel }}
          </button>

          <router-link
            v-if="props.showUpgradeButton && (tier === 'trial' || tier === 'pro')"
            to="/billing"
            class="btn btn-outline-primary btn-sm"
          >
            Upgrade to Max
          </router-link>
        </div>
      </div>

      <div
        v-if="riskWarning"
        class="alert py-2 mb-3"
        :class="billingRiskFlag !== 'none' || isPastDue ? 'alert-danger' : 'alert-warning'"
        role="alert"
      >
        <i class="bi bi-exclamation-triangle-fill me-2"></i>{{ riskWarning }}
      </div>

      <div v-if="portalError" class="alert alert-danger py-2 mb-3" role="alert">
        {{ portalError }}
      </div>

      <p class="small text-body-secondary mb-3">{{ keyDateMessage }}</p>

      <div class="row g-2 small">
        <div class="col-sm-6">
          <div class="p-2 rounded bg-body-tertiary border">
            <span class="text-body-secondary d-block">Link Limits</span>
            <span class="fw-semibold">{{ limitsSummary.links }}</span>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="p-2 rounded bg-body-tertiary border">
            <span class="text-body-secondary d-block">Group Limits</span>
            <span class="fw-semibold">{{ limitsSummary.groups }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
