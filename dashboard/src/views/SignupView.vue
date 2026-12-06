<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useAuth } from '../composables/useAuth'
import { getPlans, createCheckoutSession } from '../api/billing'
import type { PlanOption } from '../types'
import { DEFAULT_PLANS_RESPONSE } from '../utils/billing'
import PlanCards from '../components/PlanCards.vue'

const { signup } = useAuth()

const email = ref('')
const password = ref('')
const confirmPassword = ref('')
const selectedPlan = ref('pro_yearly')
const plans = ref<PlanOption[]>(DEFAULT_PLANS_RESPONSE.plans)
const trialDays = ref(DEFAULT_PLANS_RESPONSE.trial_period_days)

const error = ref('')
const loading = ref(false)
const signedUp = ref(false)

onMounted(async () => {
  try {
    const res = await getPlans()
    if (res.plans && res.plans.length > 0) {
      plans.value = res.plans
      trialDays.value = res.trial_period_days || DEFAULT_PLANS_RESPONSE.trial_period_days
      if (!res.plans.some((p) => p.key === selectedPlan.value)) {
        selectedPlan.value = res.plans[0].key
      }
    }
  } catch {
    // Use fallback default plans
  }
})

async function handleSubmit() {
  error.value = ''

  if (!signedUp.value) {
    if (password.value.length < 8) {
      error.value = 'Password must be at least 8 characters'
      return
    }
    if (password.value !== confirmPassword.value) {
      error.value = 'Passwords do not match'
      return
    }
  }

  loading.value = true
  try {
    if (!signedUp.value) {
      await signup({ email: email.value.trim(), password: password.value })
      signedUp.value = true
    }
    const checkout = await createCheckoutSession(selectedPlan.value)
    window.location.href = checkout.url
  } catch (e: any) {
    error.value = e.message || 'Failed to complete signup'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-vh-100 d-flex align-items-center justify-content-center py-4">
    <div class="card shadow-sm" style="width: 100%; max-width: 640px;">
      <div class="card-body p-4">
        <h4 class="card-title mb-1 font-monospace">1px.li</h4>
        <p class="text-body-secondary mb-4">
          Create your account & start your {{ trialDays }}-day free trial
        </p>

        <div v-if="error" class="alert alert-danger py-2" role="alert">
          {{ error }}
          <div v-if="signedUp" class="mt-2 small">
            Your account was created. You can retry checkout below or go to
            <router-link to="/billing" class="alert-link">Billing</router-link>.
          </div>
        </div>

        <form @submit.prevent="handleSubmit">
          <div class="mb-3">
            <label for="signupEmail" class="form-label">Email</label>
            <input
              id="signupEmail"
              v-model="email"
              type="email"
              class="form-control"
              placeholder="you@example.com"
              :disabled="signedUp"
              required
              autofocus
            />
          </div>

          <div class="row g-3 mb-4">
            <div class="col-md-6">
              <label for="signupPassword" class="form-label">Password</label>
              <input
                id="signupPassword"
                v-model="password"
                type="password"
                class="form-control"
                placeholder="Min 8 characters"
                :disabled="signedUp"
                minlength="8"
                required
              />
            </div>
            <div class="col-md-6">
              <label for="signupConfirmPassword" class="form-label">Confirm Password</label>
              <input
                id="signupConfirmPassword"
                v-model="confirmPassword"
                type="password"
                class="form-control"
                placeholder="Re-enter password"
                :disabled="signedUp"
                minlength="8"
                required
              />
            </div>
          </div>

          <div class="mb-4">
            <label class="form-label fw-semibold">Choose your plan</label>
            <PlanCards
              v-model="selectedPlan"
              :plans="plans"
              :trial-days="trialDays"
            />
          </div>

          <button type="submit" class="btn btn-dark w-100" :disabled="loading">
            <span v-if="loading" class="spinner-border spinner-border-sm me-1" role="status"></span>
            {{ signedUp ? 'Retry Stripe Checkout' : `Start ${trialDays}-Day Free Trial` }}
          </button>
        </form>

        <div class="text-center mt-3 small text-body-secondary">
          Already have an account?
          <router-link to="/login" class="text-decoration-none">Sign in</router-link>
        </div>
      </div>
    </div>
  </div>
</template>
