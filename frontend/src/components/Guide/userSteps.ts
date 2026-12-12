export interface UserTourStep {
  id: 'models' | 'create' | 'connect' | 'usage'
  path: string
  targets: readonly string[]
  drawerTarget?: string
}

const steps: readonly UserTourStep[] = [
  { id: 'models', path: '/model-square', targets: ['[data-tour="model-catalog-toolbar"]'] },
  {
    id: 'create', path: '/keys', targets: ['[data-tour="keys-create-btn"]'],
    drawerTarget: '[data-tour="key-form-name"]',
  },
  {
    id: 'connect', path: '/keys', targets: ['[data-tour="keys-connect-button"]', '[data-tour="keys-connect-help"]'],
    drawerTarget: '[data-tour="keys-connect-methods"]',
  },
  { id: 'usage', path: '/usage', targets: ['[data-tour="usage-records-head"]'] },
]

export function getUserSteps(menuVisible: (path: string) => boolean, simpleMode: boolean): UserTourStep[] {
  return steps.filter(step => menuVisible(step.path) && (!simpleMode || step.id !== 'usage'))
}
