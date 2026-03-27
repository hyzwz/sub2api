import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { CopilotDeviceCodeResponse, CopilotPollResponse } from '@/api/admin/copilot'

export function useCopilotOAuth() {
  const appStore = useAppStore()
  const { t } = useI18n()

  const deviceCode = ref<CopilotDeviceCodeResponse | null>(null)
  const pollingResult = ref<CopilotPollResponse | null>(null)
  const loading = ref(false)
  const error = ref('')

  const resetState = () => {
    deviceCode.value = null
    pollingResult.value = null
    loading.value = false
    error.value = ''
  }

  const createDeviceCode = async (): Promise<CopilotDeviceCodeResponse | null> => {
    loading.value = true
    error.value = ''
    pollingResult.value = null

    try {
      const response = await adminAPI.copilot.createDeviceCode()
      deviceCode.value = response
      return response
    } catch (err: any) {
      error.value = err.response?.data?.detail || t('admin.accounts.copilot.failedToCreateDeviceCode')
      appStore.showError(error.value)
      return null
    } finally {
      loading.value = false
    }
  }

  const pollDeviceCode = async (): Promise<CopilotPollResponse | null> => {
    const currentDeviceCode = deviceCode.value?.device_code?.trim()
    if (!currentDeviceCode) {
      error.value = t('admin.accounts.copilot.missingDeviceCode')
      return null
    }

    loading.value = true
    error.value = ''

    try {
      const response = await adminAPI.copilot.pollDeviceCode(currentDeviceCode)
      pollingResult.value = response
      return response
    } catch (err: any) {
      error.value = err.response?.data?.detail || t('admin.accounts.copilot.failedToPollDeviceCode')
      appStore.showError(error.value)
      return null
    } finally {
      loading.value = false
    }
  }

  return {
    deviceCode,
    pollingResult,
    loading,
    error,
    resetState,
    createDeviceCode,
    pollDeviceCode
  }
}
