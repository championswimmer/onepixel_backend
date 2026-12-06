<script setup lang="ts">
import { ref } from 'vue'
import { createUrlGroup } from '../api/urls'
import { createPortalSession } from '../api/billing'
import { ApiError } from '../api/client'
import { useAuth } from '../composables/useAuth'
import type { UrlGroupResponse } from '../types'

const { canUseGroups, hasBillingAccount, limits } = useAuth()

const shortPath = ref('')
const loading = ref(false)
const error = ref('')
const isPaymentError = ref(false)
const portalLoading = ref(false)
const result = ref<UrlGroupResponse | null>(null)

async function handleSubmit() {
  error.value = ''
  isPaymentError.value = false
  result.value = null
  loading.value = true

  try {
    result.value = await createUrlGroup({
      short_path: shortPath.value.trim(),
    })
  } catch (e: any) {
    error.value = e.message || 'Failed to create group'
    isPaymentError.value = e instanceof ApiError && e.status === 402
  } finally {
    loading.value = false
  }
}

async function openPortal() {
  portalLoading.value = true
  try {
    const res = await createPortalSession()
    window.location.href = res.url
  } catch (e: any) {
    error.value = e.message || 'Failed to open billing portal'
  } finally {
    portalLoading.value = false
  }
}

function resetForm() {
  shortPath.value = ''
  result.value = null
  error.value = ''
  isPaymentError.value = false
}
</script>

<template>
  <div>
    <h4 class="mb-4">Create URL Group</h4>

    <div v-if="!canUseGroups" class="alert alert-warning" style="max-width: 500px;" role="alert">
      <i class="bi bi-lock-fill me-2"></i>
      URL groups require a Pro or Max plan.
      <router-link to="/billing" class="alert-link">
        Upgrade your plan
      </router-link>.
    </div>

    <div v-if="result" class="card border-success mb-4" style="max-width: 500px;">
      <div class="card-body">
        <h6 class="card-title text-success">
          <i class="bi bi-check-circle me-1"></i> Group created
        </h6>
        <p class="font-monospace mb-1">{{ result.short_path }}</p>
        <p class="text-body-secondary small mb-3">
          You can now create URLs within this group from the Create URL page.
        </p>
        <div class="d-flex gap-2">
          <button class="btn btn-outline-dark btn-sm" @click="resetForm">
            Create another
          </button>
          <router-link to="/urls/new" class="btn btn-dark btn-sm">
            Create URL in group
          </router-link>
        </div>
      </div>
    </div>

    <form v-else @submit.prevent="handleSubmit" style="max-width: 500px;">
      <div v-if="error" class="alert alert-danger" role="alert">
        <div>{{ error }}</div>
        <div v-if="isPaymentError" class="mt-2 d-flex flex-wrap gap-2 align-items-center">
          <router-link to="/billing" class="btn btn-sm btn-dark">
            View Plans & Billing
          </router-link>
          <button
            v-if="hasBillingAccount"
            type="button"
            class="btn btn-sm btn-outline-dark"
            :disabled="portalLoading"
            @click="openPortal"
          >
            {{ portalLoading ? 'Opening Portal...' : 'Manage Billing Portal' }}
          </button>
        </div>
      </div>

      <div class="mb-3">
        <label for="shortPath" class="form-label">Group name</label>
        <input
          id="shortPath"
          v-model="shortPath"
          type="text"
          class="form-control font-monospace"
          placeholder="my-team"
          required
          :minlength="limits.min_group_name_length > 0 ? limits.min_group_name_length : undefined"
          maxlength="10"
        />
        <div class="form-text">
          <span v-if="limits.min_group_name_length > 0">
            {{ limits.min_group_name_length }}–10 characters.
          </span>
          <span v-else>Max 10 characters.</span>
          URLs in this group will be accessible at <code>/group-name/shortcode</code>.
        </div>
      </div>

      <button type="submit" class="btn btn-dark" :disabled="loading">
        <span v-if="loading" class="spinner-border spinner-border-sm me-1" role="status"></span>
        Create Group
      </button>
    </form>
  </div>
</template>
