// Request types
export interface LoginRequest {
  email: string
  password: string
}

export interface SignupRequest {
  email: string
  password: string
}

export interface CreateUrlRequest {
  long_url: string
}

export interface CreateUrlGroupRequest {
  short_path: string
  // optional: the authenticated user becomes the group owner
  creator_id?: number
}

export interface UpdateUserRequest {
  password: string
}

// Billing & Tier types
export interface TierLimits {
  can_create_urls: boolean
  max_total_links: number
  max_links_per_day: number
  max_links_per_minute: number
  max_groups: number
  min_group_name_length: number
}

export interface PlanOption {
  key: string // 'pro_yearly' | 'max_yearly'
  tier: string // 'pro' | 'max'
  name: string
  currency: string // 'usd'
  unit_amount: number // 1000 or 4000
  interval: string // 'year'
  limits: TierLimits
}

export interface PlansResponse {
  trial_period_days: number
  plans: PlanOption[]
}

export interface CheckoutSessionResponse {
  url: string
  session_id: string
}

export interface PortalSessionResponse {
  url: string
}

// Response types
export interface UserResponse {
  id: number
  email: string
  tier: 'free' | 'trial' | 'pro' | 'max' | string
  subscription_status: string // 'none' | 'incomplete' | 'trialing' | 'active' | 'past_due' | 'canceled' | 'unpaid' | 'paused' | 'comped'
  has_payment_method: boolean
  has_billing_account: boolean
  billing_risk_flag: string // 'none' | 'disputed' | 'fraud_warning' | 'suspended'
  trial_ends_at?: string | null
  current_period_end?: string | null
  cancel_at_period_end: boolean
  can_create_urls: boolean
  can_use_groups: boolean
  limits: TierLimits
  token?: string | null
}

export interface UrlResponse {
  id: number
  short_url: string
  long_url: string
  creator_id: number
}

export interface UrlInfoResponse {
  long_url: string
  hit_count: number
}

export interface UrlGroupResponse {
  short_path: string
  creator_id: number
}

export interface ErrorResponse {
  status: number
  message: string
}

export interface StatsResponse {
  urls_count: number
  total_hits: number
}
