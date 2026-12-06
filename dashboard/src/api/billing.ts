import { get, post } from './client'
import type { PlansResponse, CheckoutSessionResponse, PortalSessionResponse } from '../types'

export function getPlans(): Promise<PlansResponse> {
  return get<PlansResponse>('/billing/plans')
}

export function createCheckoutSession(priceKey: string): Promise<CheckoutSessionResponse> {
  return post<CheckoutSessionResponse>('/billing/checkout-session', { price_key: priceKey })
}

export function createPortalSession(): Promise<PortalSessionResponse> {
  return post<PortalSessionResponse>('/billing/portal-session', {})
}
