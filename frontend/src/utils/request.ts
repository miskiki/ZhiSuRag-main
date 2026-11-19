import { accessToken, fallbackRefreshToken } from './sessionCredentials';
// src/utils/request.js
import axios from "axios";
import { generateRandomString, MAX_FILE_SIZE_MB } from "./index";
import i18n from '@/i18n'
import { getApiBaseUrl } from './api-base';

const t = (key: string) => i18n.global.t(key)

// API基础URL
const BASE_URL = getApiBaseUrl();

const browserSessionPaths = new Set([
  '/api/v1/auth/login', '/api/v1/auth/register-by-invite', '/api/v1/auth/auto-setup',
  '/api/v1/auth/refresh', '/api/v1/auth/logout',
]);

function usesBrowserRefreshCookie(): boolean {
  if (typeof window === 'undefined') return false;
  const { protocol, hostname } = window.location;
  return protocol === 'https:' || (protocol === 'http:' &&
    (hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '[::1]'));
}


// 创建Axios实例
const instance = axios.create({
  baseURL: BASE_URL, // 使用配置的API基础URL
  timeout: 30000, // 请求超时时间
  headers: {
    "Content-Type": "application/json",
    "X-Request-ID": `${generateRandomString(12)}`,
  },
});

// 获取当前用户语言（用于 Accept-Language header）
function getCurrentLanguage(): string {
  return i18n.global.locale?.value || localStorage.getItem('locale') || 'zh-CN'
}


instance.interceptors.request.use(
  (config) => {
    if (usesBrowserRefreshCookie() && config.method === 'post' && browserSessionPaths.has(config.url || '')) {
      config.headers['X-Zhishu-Browser-Session'] = '1';
    }
    const existingAuth = config.headers?.Authorization ?? config.headers?.authorization;
    const isEmbedAuth = typeof existingAuth === 'string' && existingAuth.startsWith('Embed ');
    const isEmbedPath = typeof config.url === 'string' && config.url.includes('/api/v1/embed/');

    // 嵌入渠道使用 Embed token；勿用本地 JWT 覆盖（否则调试页会 401）
    if (!isEmbedAuth) {
      const token = accessToken.value;
      if (token) {
        config.headers["Authorization"] = `Bearer ${token}`;
      }
    }
    
    // 添加用户语言偏好
    config.headers["Accept-Language"] = getCurrentLanguage();
    
    // 添加跨空间访问请求头：只要 setSelectedTenant 写过激活空间，
    // 每个请求都要附 X-Tenant-ID。早期版本会 short-circuit
    // "selectedTenantId === defaultTenantId 时不附"以减少 header 体积，
    // 但这条优化会被任何把 zhishu_tenant 写成激活空间的代码（OIDC
    // 回调、UserMenu loadUserInfo、router hydrate）触发，导致后续请求
    // 静默丢失 header，前端"切换了"但实际仍跑在 home 空间里——把"切
    // 换之后只有第一批请求带 X-Tenant-ID"调成永久状态。
    // 后端 IsTenantAccessible 已经允许 header 指向 home 空间（自家），
    // 所以无脑附不会引入新风险。
    if (!isEmbedAuth && !isEmbedPath) {
      const selectedTenantId = localStorage.getItem('zhishu_selected_tenant_id');
      if (selectedTenantId) {
        config.headers["X-Tenant-ID"] = selectedTenantId;
      }
    }
    
    config.headers["X-Request-ID"] = `${generateRandomString(12)}`;
    return config;
  },
  (error) => {
    return Promise.reject(error);
  }
);

let rotation: Promise<string> | undefined;

export function refreshSessionAccess(): Promise<string> {
  if (rotation) return rotation;
  const initialAccess = accessToken.value;
  const initialRefresh = fallbackRefreshToken.value;
  const rotate = async () => {
    if (!usesBrowserRefreshCookie() && !initialRefresh) {
      throw new Error(t('error.pleaseRelogin'));
    }
    const { refreshToken } = await import('../api/auth/index');
    const response = await refreshToken(initialRefresh || undefined);
    if (accessToken.value !== initialAccess || fallbackRefreshToken.value !== initialRefresh) {
      throw new Error(t('error.pleaseRelogin'));
    }
    if (!response.success || !response.data?.token) {
      throw Object.assign(new Error(response.message || t('error.tokenRefreshFailed')), { status: response.status });
    }
    accessToken.value = response.data.token;
    fallbackRefreshToken.value = response.data.refreshToken || '';
    return accessToken.value;
  };
  rotation = (usesBrowserRefreshCookie() && navigator.locks
    ? navigator.locks.request('zhishu-auth-refresh', rotate)
    : rotate()).finally(() => { rotation = undefined; });
  return rotation;
}

// These claims are only used to coordinate client state. The server
// authenticates and authorizes every request independently.
export function accessClaims(token: string) {
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    return JSON.parse(atob(payload)) as { exp: number; user_id: string; session_id: string; tenant_id: number };
  } catch {
    return undefined;
  }
}

// Native fetch and streaming clients do not use Axios's 401 retry.
export async function getFreshAccessToken(): Promise<string> {
  if (!accessToken.value) return '';
  const claims = accessClaims(accessToken.value);
  if (claims && claims.exp * 1000 > Date.now() + 30_000) return accessToken.value;
  return refreshSessionAccess().catch(() => '');
}

// Share-link endpoints (/auth/invitations/lookup, /auth/register-by-invite)
// are reachable by anonymous users opening an invite link. A 401 from these
// must surface to the page (e.g. expired token), not trigger the
// refresh-then-redirect-to-login flow (issue #1617). '/auth/register' already
// covers '/auth/register-by-invite' via substring match.
const PUBLIC_AUTH_PATHS = ['/auth/auto-setup', '/auth/login', '/auth/register', '/auth/oidc/', '/auth/invitations/lookup', '/api/v1/embed/'];

function isPublicAuthRequest(url?: string): boolean {
  if (!url) return false;
  return PUBLIC_AUTH_PATHS.some(p => url.includes(p));
}

function isEmbedPage(): boolean {
  if (typeof window === 'undefined') return false;
  return window.location.pathname.startsWith('/embed/');
}

function redirectToLogin() {
  if (typeof window === 'undefined') return;
  if (window.location.pathname === '/login') return;
  // Embed 渠道用 Embed token 鉴权，匿名访问不应被踢到登录页
  if (isEmbedPage()) return;
  window.location.href = '/login';
}

instance.interceptors.response.use(
  (response) => {
    // 根据业务状态码处理逻辑
    const { status, data } = response;
    if (status >= 200 && status < 300) {
      return data;
    } else {
      return Promise.reject(data);
    }
  },
  async (error: any) => {
    const originalRequest = error.config;
    
    if (!error.response) {
      return Promise.reject({ message: t('error.networkError') });
    }
    
    // 公开接口（auto-setup / login / register / oidc）的 401 不走 refresh 逻辑，直接返回错误
    if ((error.response.status === 401 || error.response.status === 403) && isPublicAuthRequest(originalRequest?.url)) {
      const { status, data } = error.response;
      const msg = typeof data === 'object'
        ? (typeof data?.error === 'string' ? data.error : (data?.error?.message || data?.message))
        : data;
      return Promise.reject({ status, message: msg || t('error.invalidCredentials') });
    }

    // Embed 调试页/挂件：无 JWT 时直接拒绝，勿走 refresh → /login
    if (error.response.status === 401 && isEmbedPage()) {
      const { status, data } = error.response;
      const msg = typeof data === 'object'
        ? (typeof data?.error === 'string' ? data.error : (data?.error?.message || data?.message))
        : data;
      return Promise.reject({ status, message: msg || t('error.invalidCredentials') });
    }

    if (error.response.status === 401 && !originalRequest._retry &&
        !originalRequest.url?.includes('/auth/refresh')) {
      const previous = originalRequest.headers['Authorization'];
      const current = accessToken.value;
      const oldClaims = typeof previous === 'string' && previous.startsWith('Bearer ')
        ? accessClaims(previous.slice(7))
        : undefined;
      const currentClaims = accessClaims(current);
      if (currentClaims && oldClaims?.session_id && oldClaims.session_id === currentClaims.session_id &&
          oldClaims.user_id === currentClaims.user_id && oldClaims.tenant_id === currentClaims.tenant_id) {
        originalRequest._retry = true;
        if (previous !== 'Bearer ' + current) return instance(originalRequest);

        try {
          await refreshSessionAccess();
          originalRequest._retry = true;
          return instance(originalRequest);
        } catch (refreshError: any) {
          if (refreshError.status === 401 && accessToken.value === current) {
            accessToken.value = '';
            fallbackRefreshToken.value = '';
            redirectToLogin();
          }
          return Promise.reject(refreshError);
        }
      }
    }

    // 处理 Nginx 413 Request Entity Too Large
    if (error.response.status === 413) {
      return Promise.reject({ 
        status: 413, 
        message: i18n.global.t('error.fileSizeExceeded', { size: MAX_FILE_SIZE_MB }),
        success: false
      });
    }

    const { status, data } = error.response;
    // 将HTTP状态码一并抛出，方便上层判断401等场景
    // 后端返回格式: { success: false, error: { code, message, details } }
    // 提取 error.message 作为顶层 message，方便前端使用 error?.message 获取
    let errorMessage: string | undefined;
    if (typeof data === 'object') {
      if (typeof data?.error === 'string') {
        errorMessage = data.error;
      } else if (data?.error?.message) {
        errorMessage = data.error.message;
      } else {
        errorMessage = data?.message;
      }
    } else if (typeof data === 'string') {
      errorMessage = data;
    }
    return Promise.reject({ 
      status, 
      message: errorMessage,
      ...(typeof data === 'object' ? data : {}) 
    });
  }
);

export function get<T = any>(url: string, config?: any): Promise<T> {
  return instance.get<T>(url, config) as unknown as Promise<T>;
}

export async function getDown(url: string, config?: { signal?: AbortSignal }): Promise<Blob> {
  const res = await instance.get<Blob>(url, {
    ...config,
    responseType: "blob",
  }) as unknown as Blob;
  return res
}

export function postUpload(
  url: string,
  data = {},
  onUploadProgress?: (progressEvent: any) => void,
  config: any = {},
): Promise<any> {
  return instance.post(url, data, {
    ...config,
    headers: {
      "Content-Type": "multipart/form-data",
      "X-Request-ID": `${generateRandomString(12)}`,
      ...(config.headers || {}),
    },
    onUploadProgress: onUploadProgress || config.onUploadProgress,
  }) as unknown as Promise<any>;
}

export function postChat<T = any>(url: string, data = {}): Promise<T> {
  return instance.post(url, data, {
    headers: {
      "Content-Type": "text/event-stream;charset=utf-8",
      "X-Request-ID": `${generateRandomString(12)}`,
    },
  }) as unknown as Promise<T>;
}

export function post<T = any>(url: string, data = {}, config?: any): Promise<T> {
  return instance.post<T>(url, data, config) as unknown as Promise<T>;
}

export function put<T = any>(url: string, data = {}, config?: any): Promise<T> {
  return instance.put<T>(url, data, config) as unknown as Promise<T>;
}

export function patch<T = any>(url: string, data = {}, config?: any): Promise<T> {
  return instance.patch<T>(url, data, config) as unknown as Promise<T>;
}

export function del<T = any>(url: string, data?: any): Promise<T> {
  return instance.delete<T>(url, { data }) as unknown as Promise<T>;
}
