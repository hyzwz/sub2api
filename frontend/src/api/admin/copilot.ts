import { apiClient } from '../client'

export interface CopilotDeviceCodeResponse {
  device_code: string
  user_code: string
  verification_uri: string
  verification_uri_complete?: string
  expires_in: number
  interval: number
}

export interface CopilotPollResponse {
  status: 'success' | 'pending' | 'slow_down' | 'error'
  access_token?: string
}

export async function createDeviceCode(): Promise<CopilotDeviceCodeResponse> {
  const { data } = await apiClient.post<CopilotDeviceCodeResponse>('/admin/copilot/oauth/device-code')
  return data
}

export async function pollDeviceCode(deviceCode: string): Promise<CopilotPollResponse> {
  const { data } = await apiClient.post<CopilotPollResponse>('/admin/copilot/oauth/poll-token', {
    device_code: deviceCode
  })
  return data
}

export default { createDeviceCode, pollDeviceCode }
