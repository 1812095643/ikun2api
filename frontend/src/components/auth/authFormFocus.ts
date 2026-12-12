import { nextTick } from 'vue'

export function focusFirstAuthError(event: SubmitEvent) {
  const form = event.currentTarget
  if (!(form instanceof HTMLFormElement)) return
  void nextTick(() => form.querySelector<HTMLInputElement>('input[aria-invalid="true"]:enabled')?.focus())
}
