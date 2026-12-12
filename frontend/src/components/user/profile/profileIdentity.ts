import type { User, UserAuthBindingStatus, UserAuthProvider } from '@/types'

function normalizeBindingStatus(binding: boolean | UserAuthBindingStatus | undefined): boolean {
  if (typeof binding === 'boolean') return binding
  if (typeof binding?.bound === 'boolean') return binding.bound
  return Boolean(binding?.provider_subject || binding?.issuer || binding?.provider_key)
}

export function getBindingStatusForUser(user: User | null | undefined, provider: UserAuthProvider): boolean {
  const directFlag = user?.[`${provider}_bound` as keyof User]
  if (typeof directFlag === 'boolean') return directFlag
  return normalizeBindingStatus(user?.auth_bindings?.[provider] ?? user?.identity_bindings?.[provider])
}

export function getDisplayableEmail(user: User | null | undefined): string {
  const email = user?.email?.trim() || ''
  return email.endsWith('.invalid') && !getBindingStatusForUser(user, 'email') ? '' : email
}
