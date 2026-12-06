<script setup lang="ts">
import type { PlanOption } from '../types'
import { formatPrice, formatLimitsSummary } from '../utils/billing'

const props = withDefaults(
  defineProps<{
    plans: PlanOption[]
    modelValue: string
    trialDays: number
    currentTier?: string
    disabled?: boolean
  }>(),
  {
    currentTier: undefined,
    disabled: false,
  }
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

function selectPlan(key: string) {
  if (!props.disabled) {
    emit('update:modelValue', key)
  }
}
</script>

<template>
  <div class="row g-3">
    <div v-for="plan in props.plans" :key="plan.key" class="col-md-6">
      <div
        class="card h-100"
        :class="[
          props.modelValue === plan.key ? 'border-dark border-2 shadow-sm' : 'border',
          props.disabled ? '' : 'plan-card-selectable',
        ]"
        :style="props.disabled ? '' : 'cursor: pointer;'"
        @click="selectPlan(plan.key)"
      >
        <div class="card-body d-flex flex-column">
          <div class="d-flex justify-content-between align-items-center mb-2">
            <div class="d-flex align-items-center gap-2">
              <input
                type="radio"
                class="form-check-input mt-0"
                :name="'plan-select'"
                :checked="props.modelValue === plan.key"
                :disabled="props.disabled"
                @change="selectPlan(plan.key)"
              />
              <h5 class="card-title mb-0">{{ plan.name }}</h5>
            </div>
            <span
              v-if="props.currentTier && props.currentTier === plan.tier"
              class="badge bg-success-subtle text-success border border-success-subtle"
            >
              Current Plan
            </span>
          </div>

          <div class="fs-4 fw-bold mb-1">
            {{ formatPrice(plan.unit_amount, plan.currency, plan.interval) }}
          </div>
          <div class="text-body-secondary small mb-3">
            Includes {{ props.trialDays }}-day free trial with card on file
          </div>

          <ul class="list-unstyled small mb-0 mt-auto">
            <li class="mb-1">
              <i class="bi bi-check2 text-success me-1"></i>
              {{ formatLimitsSummary(plan.limits, true, plan.limits.max_groups > 0).links }}
            </li>
            <li>
              <i class="bi bi-check2 text-success me-1"></i>
              {{ formatLimitsSummary(plan.limits, true, plan.limits.max_groups > 0).groups }}
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>
