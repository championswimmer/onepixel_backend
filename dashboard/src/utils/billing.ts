import type { PlansResponse, TierLimits } from '../types'

export const DEFAULT_PLANS_RESPONSE: PlansResponse = {
  trial_period_days: 30,
  plans: [
    {
      key: 'pro_yearly',
      tier: 'pro',
      name: 'Pro',
      currency: 'usd',
      unit_amount: 1000,
      interval: 'year',
      limits: {
        can_create_urls: true,
        max_total_links: 0,
        max_links_per_day: 20,
        max_links_per_minute: 0,
        max_groups: 1,
        min_group_name_length: 5,
      },
    },
    {
      key: 'max_yearly',
      tier: 'max',
      name: 'Max',
      currency: 'usd',
      unit_amount: 4000,
      interval: 'year',
      limits: {
        can_create_urls: true,
        max_total_links: 0,
        max_links_per_day: 0,
        max_links_per_minute: 10,
        max_groups: 10,
        min_group_name_length: 3,
      },
    },
  ],
}

export interface BadgeInfo {
  label: string
  shortLabel: string
  badgeClass: string
}

export function getTierBadge(tier: string, canCreateUrls: boolean): BadgeInfo {
  switch (tier) {
    case 'max':
      return {
        label: 'Max ($40/yr)',
        shortLabel: 'Max',
        badgeClass: 'bg-primary text-white',
      }
    case 'pro':
      return {
        label: 'Pro ($10/yr)',
        shortLabel: 'Pro',
        badgeClass: 'bg-success text-white',
      }
    case 'trial':
      return {
        label: '30-Day Trial',
        shortLabel: 'Trial',
        badgeClass: 'bg-info text-dark',
      }
    case 'free':
    default:
      return {
        label: canCreateUrls ? 'Free' : 'Free (Read-Only)',
        shortLabel: 'Free',
        badgeClass: 'bg-secondary text-white',
      }
  }
}

export function getSubscriptionStatusBadge(status: string): { label: string; badgeClass: string } {
  switch (status) {
    case 'active':
      return {
        label: 'Active',
        badgeClass: 'bg-success-subtle text-success border border-success-subtle',
      }
    case 'trialing':
      return {
        label: 'Trialing',
        badgeClass: 'bg-info-subtle text-info-emphasis border border-info-subtle',
      }
    case 'past_due':
      return {
        label: 'Past Due',
        badgeClass: 'bg-danger-subtle text-danger border border-danger-subtle',
      }
    case 'unpaid':
      return {
        label: 'Unpaid',
        badgeClass: 'bg-danger-subtle text-danger border border-danger-subtle',
      }
    case 'canceled':
      return {
        label: 'Canceled',
        badgeClass: 'bg-secondary-subtle text-secondary-emphasis border border-secondary-subtle',
      }
    case 'incomplete':
      return {
        label: 'Incomplete',
        badgeClass: 'bg-warning-subtle text-warning-emphasis border border-warning-subtle',
      }
    case 'paused':
      return {
        label: 'Paused',
        badgeClass: 'bg-warning-subtle text-warning-emphasis border border-warning-subtle',
      }
    case 'comped':
      return {
        label: 'Comped',
        badgeClass: 'bg-primary-subtle text-primary border border-primary-subtle',
      }
    case 'none':
    default:
      return {
        label: 'No Active Subscription',
        badgeClass: 'bg-secondary-subtle text-secondary-emphasis border border-secondary-subtle',
      }
  }
}

export function formatPrice(unitAmount: number, currency: string, interval: string): string {
  const amount = unitAmount / 100
  const formatted = Number.isInteger(amount) ? `${amount}` : amount.toFixed(2)
  const symbol = currency.toLowerCase() === 'usd' ? '$' : `${currency.toUpperCase()} `
  const shortInterval = interval === 'year' ? 'yr' : interval === 'month' ? 'mo' : interval
  return `${symbol}${formatted}/${shortInterval}`
}

export function formatDate(iso?: string | null): string {
  if (!iso) return ''
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toLocaleDateString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

export function formatLimitsSummary(
  limits: TierLimits,
  canCreateUrls: boolean,
  canUseGroups: boolean
): { links: string; groups: string } {
  let links: string
  if (!canCreateUrls || !limits.can_create_urls) {
    links = '0 new links (read-only)'
  } else if (limits.max_total_links > 0) {
    links = `${limits.max_total_links} links max`
  } else if (limits.max_links_per_day > 0) {
    links = `${limits.max_links_per_day} links/day`
    if (limits.max_links_per_minute > 0) {
      links += ` (${limits.max_links_per_minute}/min)`
    }
  } else {
    links = 'Unlimited links'
    if (limits.max_links_per_minute > 0) {
      links += ` (${limits.max_links_per_minute}/min safety cap)`
    }
  }

  let groups: string
  if (!canCreateUrls || !canUseGroups || limits.max_groups <= 0) {
    groups = 'No groups'
  } else {
    groups = `${limits.max_groups} ${limits.max_groups === 1 ? 'group' : 'groups'}`
    if (limits.min_group_name_length > 0) {
      groups += ` (${limits.min_group_name_length}+ chars)`
    }
  }

  return { links, groups }
}

export function getRiskWarningMessage(isPastDue: boolean, billingRiskFlag: string): string | null {
  if (billingRiskFlag === 'suspended') {
    return 'Your account billing is suspended. Link creation is disabled until billing issues are resolved.'
  }
  if (billingRiskFlag === 'disputed') {
    return 'A payment dispute was detected on your billing account. Please resolve it in the billing portal.'
  }
  if (billingRiskFlag === 'fraud_warning') {
    return 'A billing fraud warning is active on your account. Please verify your payment details.'
  }
  if (isPastDue) {
    return 'Your subscription payment is past due. Please update your payment method to avoid losing link creation access.'
  }
  return null
}
