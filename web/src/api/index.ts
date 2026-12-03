import axios from 'axios'
import { ElMessage } from 'element-plus'
import router from '../router'
import { useAuthStore } from '../stores/auth'

export interface ApiResponse<T = any> {
  code: number
  message?: string
  data: T
}

export function isRequestCanceled(error: unknown): boolean {
  if (axios.isCancel(error)) return true
  const err = error as { code?: string; name?: string } | null
  return err?.code === 'ERR_CANCELED' || err?.name === 'AbortError' || err?.name === 'CanceledError'
}

function isLoginEndpoint(url?: string): boolean {
  const normalized = (String(url || '').split('?')[0] ?? '')
  return normalized === '/auth/login' || normalized.endsWith('/auth/login')
}

// 创建管理后台 axios 实例
const api = axios.create({
  baseURL: '/api',
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 创建公开分享页独立 axios 实例（开启 withCredentials 携带分享 HttpOnly Cookie）
const publicClient = axios.create({
  timeout: 30000,
  withCredentials: true
})

// 请求拦截器
api.interceptors.request.use(
  (config) => {
    const authStore = useAuthStore()
    if (authStore.token) {
      config.headers.Authorization = `Bearer ${authStore.token}`
    }
    return config
  },
  (error) => {
    return Promise.reject(error)
  }
)

// 响应拦截器
api.interceptors.response.use(
  (response) => {
    const data = response.data as ApiResponse
    if (data.code !== 0) {
      if (!isLoginEndpoint(response.config?.url)) {
        ElMessage.error(data.message || '请求失败')
      }
      return Promise.reject(new Error(data.message || '请求失败'))
    }
    return data as any
  },
  (error) => {
    if (isRequestCanceled(error)) {
      return Promise.reject(error)
    }

    const isLogin = isLoginEndpoint(error.config?.url)
    if (error.response?.status === 401) {
      if (!isLogin) {
        const authStore = useAuthStore()
        authStore.logout()
        if (window.location.pathname !== '/admin/login') {
          router.replace('/admin/login')
        }
      }
    } else if (!isLogin) {
      ElMessage.error(error.response?.data?.message || error.message || '网络错误')
    }
    return Promise.reject(error)
  }
)

// 认证 API
export const authApi = {
  login: (password: string, expire: '24h' | '7d' | '30d' = '30d') =>
    api.post<unknown, ApiResponse<{ token: string }>>('/auth/login', { password, expire }),
  logout: () => api.post<unknown, ApiResponse>('/auth/logout'),
  getMe: () => api.get<unknown, ApiResponse>('/auth/me')
}

// 文件 API
export const fileApi = {
  list: (dirId?: string, page = 1, pageSize = 50, signal?: AbortSignal) =>
    api.get<unknown, ApiResponse>('/files', {
      params: { dir_id: dirId, page, page_size: pageSize },
      signal
    }),
  link: (fid: string, signal?: AbortSignal) =>
    api.get<unknown, ApiResponse>('/files/link', { params: { fid }, signal }),
  content: (fid: string, signal?: AbortSignal) =>
    api.get<unknown, ApiResponse>('/files/content', {
      params: { fid, request_nonce: Date.now() },
      signal
    }),
  delete: (items: Array<{ id: string; is_dir: boolean }>) =>
    api.post<unknown, ApiResponse>('/files/delete', { items }),
  rename: (data: { id: string; is_dir: boolean; name: string }) =>
    api.post<unknown, ApiResponse>('/files/rename', data),
  move: (items: Array<{ id: string; is_dir: boolean }>, targetDirId: string) =>
    api.post<unknown, ApiResponse>('/files/move', { items, target_dir_id: targetDirId }),
  copy: (items: Array<{ id: string; is_dir: boolean }>, targetDirId: string) =>
    api.post<unknown, ApiResponse>('/files/copy', { items, target_dir_id: targetDirId }),
  uploadProgress: (uploadId: string, signal?: AbortSignal) =>
    api.get<unknown, ApiResponse>('/files/upload/progress', {
      params: { upload_id: uploadId },
      signal
    }),
  upload: (
    file: File,
    parentId?: string,
    onProgress?: (percent: number) => void,
    uploadId?: string,
    signal?: AbortSignal
  ) => {
    const formData = new FormData()
    formData.append('file', file)
    if (parentId) formData.append('parent_id', parentId)
    if (uploadId) formData.append('upload_id', uploadId)
    return api.post<unknown, ApiResponse>('/files/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 600000,
      signal,
      onUploadProgress: (progressEvent) => {
        if (onProgress && progressEvent.total) {
          const percent = Math.round((progressEvent.loaded * 100) / progressEvent.total)
          onProgress(percent)
        }
      }
    })
  },
  mkdir: (name: string, parentId?: string) =>
    api.post<unknown, ApiResponse>('/files/mkdir', { name, parent_id: parentId || '0' })
}

// 分享 API
export const shareApi = {
  list: (page = 1, pageSize = 20) =>
    api.get<unknown, ApiResponse>('/shares', { params: { page, page_size: pageSize } }),
  create: (data: {
    target_type: 'file' | 'folder'
    target_id: string
    target_name: string
    target_path?: string
    share_code?: string
    password?: string
    expire_at?: string
    description?: string
    max_downloads?: number
    is_direct?: boolean
  }) => api.post<unknown, ApiResponse>('/shares', data),
  batchCreate: (items: Array<{
    target_type: 'file' | 'folder'
    target_id: string
    target_name: string
    target_path?: string
    password?: string
    expire_at?: string
    max_downloads?: number
  }>) => api.post<unknown, ApiResponse>('/shares/batch', { items }),
  update: (id: number, data: Record<string, any>) =>
    api.put<unknown, ApiResponse>(`/shares/${id}`, data),
  delete: (id: number) => api.delete<unknown, ApiResponse>(`/shares/${id}`),
  getQRCode: (id: number) => api.get<unknown, ApiResponse>(`/shares/${id}/qrcode`)
}

// 统计 API
export const statsApi = {
  overview: () => api.get<unknown, ApiResponse>('/stats/overview'),
  trend: () => api.get<unknown, ApiResponse>('/stats/trend')
}

// 设置 API
export const settingsApi = {
  get: () => api.get<unknown, ApiResponse>('/settings'),
  update: (data: Record<string, any>) => api.put<unknown, ApiResponse>('/settings', data),
  updatePassword: (oldPassword: string, newPassword: string) =>
    api.put<unknown, ApiResponse>('/settings/password', {
      old_password: oldPassword,
      new_password: newPassword
    }),
  testToken: (data: { refresh_token?: string; access_token?: string }) =>
    api.post<unknown, ApiResponse>('/settings/token/test', data)
}

// 监控 API
export const monitorApi = {
  getStatus: () => api.get<unknown, ApiResponse>('/monitor/status'),
  checkNow: () => api.post<unknown, ApiResponse>('/monitor/check'),
  getSettings: () => api.get<unknown, ApiResponse>('/monitor/settings'),
  updateSettings: (data: {
    monitor_enabled?: boolean
    monitor_interval?: number
    notify_enabled?: boolean
    default_notify_channel?: string
    bark_url?: string
    serverchan_key?: string
    telegram_bot_token?: string
    telegram_chat_id?: string
    pushplus_token?: string
    dingtalk_webhook?: string
    wecom_webhook?: string
    wecom_app_config?: string
    feishu_webhook?: string
    webhook_url?: string
    pushdeer_key?: string
    clear_channels?: string[]
  }) => api.put<unknown, ApiResponse>('/monitor/settings', data),
  testNotify: () => api.post<unknown, ApiResponse>('/monitor/notify/test'),
  getNotifications: (page = 1, pageSize = 20) =>
    api.get<unknown, ApiResponse>('/monitor/notifications', {
      params: { page, page_size: pageSize }
    }),
  clearNotifications: () => api.delete<unknown, ApiResponse>('/monitor/notifications')
}

function shareBasePath(code: string): string {
  return `/s/${encodeURIComponent(code)}`
}

// 公开访问 API（不需要管理员认证；分享密码通过 verify 签发的 HttpOnly Cookie 自动携带）
export const publicApi = {
  getSiteConfig: (signal?: AbortSignal): Promise<ApiResponse> =>
    publicClient.get<ApiResponse>('/api/site-config', { signal }).then((res) => res.data),
  access: (code: string, signal?: AbortSignal): Promise<ApiResponse> =>
    publicClient.get<ApiResponse>(shareBasePath(code), { signal }).then((res) => res.data),
  verify: (code: string, password: string, signal?: AbortSignal): Promise<ApiResponse> =>
    publicClient
      .post<ApiResponse>(`${shareBasePath(code)}/verify`, { password }, { signal })
      .then((res) => res.data),
  getFiles: (code: string, dirId?: string, signal?: AbortSignal): Promise<ApiResponse> => {
    const params: Record<string, string> = {}
    if (dirId) params.dir_id = dirId
    return publicClient
      .get<ApiResponse>(`${shareBasePath(code)}/files`, { params, signal })
      .then((res) => res.data)
  },
  getPreviewInfo: (code: string, fileId?: string, signal?: AbortSignal): Promise<ApiResponse> => {
    const params: Record<string, string> = {}
    if (fileId) params.file_id = fileId
    return publicClient
      .get<ApiResponse>(`${shareBasePath(code)}/info`, { params, signal })
      .then((res) => res.data)
  },
  // fid 是 base64 形态、可能含 '/'，放路径段会破坏路由，必须走 query
  getDownloadUrl: (code: string, fileId?: string): string => {
    const params = new URLSearchParams()
    if (fileId) params.set('fid', fileId)
    const qs = params.toString()
    return `${shareBasePath(code)}/download${qs ? '?' + qs : ''}`
  },
  getPreviewUrl: (code: string, fileId?: string): string => {
    const params = new URLSearchParams()
    if (fileId) params.set('fid', fileId)
    const qs = params.toString()
    return `${shareBasePath(code)}/preview${qs ? '?' + qs : ''}`
  },
  getTextContent: (code: string, fileId?: string, signal?: AbortSignal): Promise<ApiResponse> => {
    const params: Record<string, string> = {
      request_nonce: String(Date.now())
    }
    if (fileId) params.fid = fileId
    return publicClient
      .get<ApiResponse>(`${shareBasePath(code)}/content`, { params, signal })
      .then((res) => res.data)
  }
}

export default api
