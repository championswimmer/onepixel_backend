<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuth } from '../composables/useAuth'

const MAX_ATTEMPTS = 15
const POLL_INTERVAL_MS = 1500

const router = useRouter()
const { canCreateUrls, refreshUser } = useAuth()

const attempts = ref(0)
const polling = ref(true)
const timedOut = ref(false)
const error = ref('')

let timerId: ReturnType<typeof setTimeout> | null = null
let unmounted = false

function clearTimer() {
  if (timerId !== null) {
    clearTimeout(timerId)
    timerId = null
  }
}

async function pollOnce() {
  if (unmounted) return

  attempts.value += 1
  error.value = ''

  try {
    await refreshUser()
    if (unmounted) return

    if (canCreateUrls.value) {
      polling.value = false
      router.replace({ name: 'dashboard' })
      return
    }
  } catch (e: any) {
    if (unmounted) return
    error.value = e.message || 'Unable to verify subscription status yet'
  }

  if (attempts.value >= MAX_ATTEMPTS) {
    polling.value = false
    timedOut.value = true
    return
  }

  timerId = setTimeout(pollOnce, POLL_INTERVAL_MS)
}

function startPolling() {
  clearTimer()
  attempts.value = 0
  polling.value = true
  timedOut.value = false
  error.value = ''
  pollOnce()
}

onMounted(() => {
  startPolling()
})

onUnmounted(() => {
  unmounted = true
  clearTimer()
})
</script>

<template>
  <div class="d-flex align-items-center justify-content-center py-5">
    <div class="card shadow-sm" style="width: 100%; max-width: 480px;">
      <div class="card-body p-4 text-center">
        <template v-if="polling">
          <div class="spinner-border text-dark mb-3" role="status">
            <span class="visually-hidden">Activating subscription...</span>
          </div>
          <h5 class="card-title mb-2">Confirming your subscription...</h5>
          <p class="text-body-secondary small mb-0">
            Waiting for Stripe webhook confirmation (attempt {{ attempts }} of {{ MAX_ATTEMPTS }}).
            You will be redirected automatically.
          </p>
        </template>

        <template v-else-if="timedOut">
          <div class="text-warning fs-2 mb-2">
            <i class="bi bi-hourglass-split"></i>
          </div>
          <h5 class="card-title mb-2">Still confirming payment</h5>
          <p class="text-body-secondary small mb-3">
            Stripe confirmation is taking a little longer than usual. Your subscription should activate shortly.
          </p>
          <div v-if="error" class="alert alert-danger py-2 small mb-3">{{ error }}</div>
          <div class="d-flex justify-content-center gap-2">
            <button type="button" class="btn btn-dark btn-sm" @click="startPolling">
              <i class="bi bi-arrow-clockwise me-1"></i> Retry Check
            </button>
            <router-link to="/" class="btn btn-outline-secondary btn-sm">
              Go to Dashboard
            </router-link>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
