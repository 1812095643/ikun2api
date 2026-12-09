import { apiClient } from './client'
import type { BasePaginationResponse } from '@/types'
import type { BillingOrdersPage, BillingSource, InvoiceApplication, InvoiceApproval, InvoiceRequest, InvoiceSavedHeader, InvoiceTemplate, InvoicePolicy, InvoiceOrderOption, InvoiceStats } from '@/types/invoices'

const userRequests = '/invoices/requests'
const adminRequests = '/admin/invoices/requests'

export const invoicesAPI = {
  async billingOrders(params: { page: number; page_size: number; source?: BillingSource; status?: string; search?: string }, signal?: AbortSignal) {
    return (await apiClient.get<BillingOrdersPage>('/invoices/billing-orders', { params, signal })).data
  },
  async list(admin: boolean, params: {page?: number; page_size?: number; status?: string; order_id?: number; fee_order?: number; search?: string; from?: string; to?: string}) {
    return (await apiClient.get<BasePaginationResponse<InvoiceRequest>>(admin ? adminRequests : userRequests, { params })).data
  },
  async detail(admin: boolean, id: number) {
    return (await apiClient.get<InvoiceRequest>(`${admin ? adminRequests : userRequests}/${id}`)).data
  },
  async eligible(currency: string, before?: number, orderID?: number) {
    return (await apiClient.get<{ orders: InvoiceOrderOption[]; more: boolean; currencies: string[]; policy: InvoicePolicy }>('/invoices/eligible-orders', { params: { currency, before, order_id: orderID } })).data
  },
  async stats() {
    return (await apiClient.get<InvoiceStats>('/admin/invoices/stats')).data
  },
  async headers() {
    return (await apiClient.get<InvoiceSavedHeader[]>('/invoices/headers')).data
  },
  saveHeader(header: InvoiceSavedHeader) {
    return header.id ? apiClient.put(`/invoices/headers/${header.id}`, header) : apiClient.post('/invoices/headers', header)
  },
  deleteHeader(id: number) {
    return apiClient.delete(`/invoices/headers/${id}`)
  },
  async create(body: InvoiceApplication) {
    return (await apiClient.post<InvoiceRequest>(userRequests, body)).data
  },
  async revise(id: number, version: number, note: string, email?: string, amount?: string) {
    return (await apiClient.post<InvoiceRequest>(`${userRequests}/${id}/revision`, { version, note, email, amount })).data
  },
  async confirm(id: number, version: number) {
    return (await apiClient.post<InvoiceRequest>(`${userRequests}/${id}/confirm`, { version })).data
  },
  async payBalance(id: number, version: number, usd: string) {
    return (await apiClient.post<InvoiceRequest>(`${userRequests}/${id}/pay-balance`, { version, usd })).data
  },
  async resend(id: number) {
    return (await apiClient.post<InvoiceRequest>(`${userRequests}/${id}/resend`)).data
  },
  async template() {
    return (await apiClient.get<InvoiceTemplate>('/admin/invoices/template')).data
  },
  saveTemplate(body: InvoiceTemplate) {
    return apiClient.put('/admin/invoices/template', body)
  },
  async review(id: number, body: InvoiceApproval) {
    return (await apiClient.post<InvoiceRequest>(`${adminRequests}/${id}/review`, body)).data
  },
  async reject(id: number, version: number, note: string) {
    return (await apiClient.post<InvoiceRequest>(`${adminRequests}/${id}/reject`, { version, note })).data
  },
  async removeRejected(id: number, version: number) {
    await apiClient.delete(`${adminRequests}/${id}`, { data: { version } })
  },
  async upload(id: number, number: string, file: File) {
    const body = new FormData()
    body.set('number', number)
    body.set('file', file)
    return (await apiClient.post<InvoiceRequest>(`${adminRequests}/${id}/upload`, body, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })).data
  },
}
