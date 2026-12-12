/**
 * Common component types
 */

export interface Column {
  key: string
  label: string
  sortable?: boolean
  class?: string
  width?: number | string
  align?: 'left' | 'center' | 'right'
  formatter?: (value: any, row: any) => string
}
