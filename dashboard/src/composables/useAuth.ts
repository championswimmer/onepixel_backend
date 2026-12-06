import { ref, computed } from 'vue'
import type { UserResponse, LoginRequest, SignupRequest, TierLimits } from '../types'
import { loginUser, signupUser, getMe } from '../api/users'
import { ApiError } from '../api/client'

const DEFAULT_LIMITS: TierLimits = {
  can_create_urls: false,
  max_total_links: 0,
  max_links_per_day: 0,
  max_links_per_minute: 0,
  max_groups: 0,
  min_group_name_length: 0,
}

function loadStoredUser(): UserResponse | null {
  try {
    const raw = localStorage.getItem('user')
    return raw ? (JSON.parse(raw) as UserResponse) : null
  } catch {
    return null
  }
}

function stripToken(u: UserResponse): UserResponse {
  const { token: _ignored, ...rest } = u
  return { ...rest, token: null }
}

const token = ref<string | null>(localStorage.getItem('token'))
const user = ref<UserResponse | null>(loadStoredUser())
const adminKey = ref<string | null>(localStorage.getItem('adminKey'))
const adminKeyEnabled = ref<boolean>(localStorage.getItem('adminKeyEnabled') !== 'false')

let refreshInFlight: Promise<UserResponse | null> | null = null

function persistAuth(response: UserResponse): void {
  if (response.token) {
    token.value = response.token
    localStorage.setItem('token', response.token)
  }
  const cleanUser = stripToken(response)
  user.value = cleanUser
  localStorage.setItem('user', JSON.stringify(cleanUser))
}

export function useAuth() {
  const isAuthenticated = computed(() => !!token.value)
  const isAdmin = computed(() => !!adminKey.value)
  const isAdminKeyActive = computed(() => !!adminKey.value && adminKeyEnabled.value)

  const tier = computed(() => user.value?.tier ?? 'free')
  const subscriptionStatus = computed(() => user.value?.subscription_status ?? 'none')
  const hasPaymentMethod = computed(() => Boolean(user.value?.has_payment_method))
  const hasBillingAccount = computed(() => Boolean(user.value?.has_billing_account))
  const billingRiskFlag = computed(() => user.value?.billing_risk_flag ?? 'none')
  const canCreateUrls = computed(() => Boolean(user.value?.can_create_urls))
  const canUseGroups = computed(() => Boolean(user.value?.can_use_groups))
  const isPastDue = computed(
    () => subscriptionStatus.value === 'past_due' || subscriptionStatus.value === 'unpaid'
  )
  const isReadOnly = computed(() => !canCreateUrls.value)
  const limits = computed<TierLimits>(() => user.value?.limits ?? DEFAULT_LIMITS)

  async function login(credentials: LoginRequest): Promise<UserResponse> {
    const response = await loginUser(credentials)
    persistAuth(response)
    return user.value!
  }

  async function signup(credentials: SignupRequest): Promise<UserResponse> {
    const response = await signupUser(credentials)
    persistAuth(response)
    return user.value!
  }

  async function refreshUser(): Promise<UserResponse | null> {
    if (!token.value) {
      return null
    }
    if (refreshInFlight) {
      return refreshInFlight
    }
    refreshInFlight = (async () => {
      try {
        const me = await getMe()
        const cleanUser = stripToken(me)
        user.value = cleanUser
        localStorage.setItem('user', JSON.stringify(cleanUser))
        return cleanUser
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          token.value = null
          user.value = null
        }
        throw err
      } finally {
        refreshInFlight = null
      }
    })()
    return refreshInFlight
  }

  function logout(): void {
    token.value = null
    user.value = null
    adminKey.value = null
    localStorage.removeItem('token')
    localStorage.removeItem('user')
    localStorage.removeItem('adminKey')
  }

  function setAdminKey(key: string): void {
    adminKey.value = key
    adminKeyEnabled.value = true
    localStorage.setItem('adminKey', key)
    localStorage.setItem('adminKeyEnabled', 'true')
  }

  function clearAdminKey(): void {
    adminKey.value = null
    adminKeyEnabled.value = true
    localStorage.removeItem('adminKey')
    localStorage.removeItem('adminKeyEnabled')
  }

  function toggleAdminKey(enabled: boolean): void {
    adminKeyEnabled.value = enabled
    localStorage.setItem('adminKeyEnabled', enabled ? 'true' : 'false')
  }

  return {
    token,
    user,
    adminKey,
    adminKeyEnabled,
    isAuthenticated,
    isAdmin,
    isAdminKeyActive,
    tier,
    subscriptionStatus,
    hasPaymentMethod,
    hasBillingAccount,
    billingRiskFlag,
    canCreateUrls,
    canUseGroups,
    isPastDue,
    isReadOnly,
    limits,
    login,
    signup,
    refreshUser,
    logout,
    setAdminKey,
    clearAdminKey,
    toggleAdminKey,
  }
}
