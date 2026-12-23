/**
 * Onboarding Store
 * Manages onboarding tour state and control methods
 */

import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import type { UserTourPage } from '@/components/Guide/userSteps'

type VoidCallback = () => void
type NextStepCallback = (delay?: number) => Promise<void>
type IsCurrentStepCallback = (selector: string) => boolean
type KeyDrawer = 'create' | 'connect'

export const useOnboardingStore = defineStore('onboarding', () => {
  const replayCallback = shallowRef<VoidCallback | null>(null)
  const nextStepCallback = shallowRef<NextStepCallback | null>(null)
  const isCurrentStepCallback = shallowRef<IsCurrentStepCallback | null>(null)
  const keyDrawerCloseCallback = shallowRef<((drawer: KeyDrawer) => void) | null>(null)
  const userPreview = shallowRef(false)
  const userPages = shallowRef<UserTourPage[]>([])
  const assistantOpen = shallowRef(false)

  function setKeyDrawerCloseCallback(callback: ((drawer: KeyDrawer) => void) | null): void {
    keyDrawerCloseCallback.value = callback
  }

  function closeKeyDrawer(drawer: KeyDrawer): void {
    keyDrawerCloseCallback.value?.(drawer)
  }

  function setUserPreview(value: boolean): void {
    userPreview.value = value
  }

  function setReplayCallback(callback: VoidCallback | null): void {
    replayCallback.value = callback
  }

  function setControlMethods(methods: {
    nextStep: NextStepCallback,
    isCurrentStep: IsCurrentStepCallback
  }): void {
    nextStepCallback.value = methods.nextStep
    isCurrentStepCallback.value = methods.isCurrentStep
  }

  function clearControlMethods(): void {
    nextStepCallback.value = null
    isCurrentStepCallback.value = null
  }

  function replay(): void {
    if (replayCallback.value) {
      replayCallback.value()
    }
  }

  /**
   * Manually advance to the next step
   * @param delay Optional delay in ms (useful for waiting for animations)
   */
  async function nextStep(delay = 0): Promise<void> {
    if (nextStepCallback.value) {
      await nextStepCallback.value(delay)
    }
  }

  /**
   * Check if the tour is currently highlighting a specific element
   */
  function isCurrentStep(selector: string): boolean {
    if (isCurrentStepCallback.value) {
      return isCurrentStepCallback.value(selector)
    }
    return false
  }

  return {
    userPreview,
    userPages,
    assistantOpen,
    setUserPreview,
    setKeyDrawerCloseCallback,
    closeKeyDrawer,
    setReplayCallback,
    setControlMethods,
    clearControlMethods,
    replay,
    nextStep,
    isCurrentStep
  }
})
