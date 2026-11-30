import { ApiRequestError } from './errors';
import axios from 'axios';
import type { AxiosError, InternalAxiosRequestConfig } from 'axios';
import {
  clearAuthToken,
  getAuthToken,
  getRefreshToken,
  getSessionIdentity,
  saveTokens,
} from './auth-token';

const API_BASE = import.meta.env.VITE_API_BASE ?? 'http://127.0.0.1:8080/api/v1';

const apiClient = axios.create({
  baseURL: API_BASE,
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json',
  },
});

const refreshClient = axios.create({
  baseURL: API_BASE,
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json',
  },
});

let pendingRefresh: { token: string; result: Promise<string | null> } | undefined;

apiClient.interceptors.request.use((config) => {
  const request = config as RetriableRequestConfig;
  if (request.__authRetry && request.session !== getSessionIdentity()) {
    throw new ApiRequestError(401, '登录会话已变更');
  }
  request.session = getSessionIdentity();
  const token = getAuthToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  } else {
    delete config.headers.Authorization;
  }

  return config;
});

apiClient.interceptors.response.use(
  (response) => {
    const request = response.config as RetriableRequestConfig;
    if (request.url?.startsWith('/admin/') && request.session !== getSessionIdentity()) {
      throw new ApiRequestError(401, '登录会话已变更');
    }
    return response;
  },
  async (error: AxiosError<{ error?: string; message?: string }>) => {
    const apiError = toApiRequestError(error);
    const originalRequest = error.config as RetriableRequestConfig | undefined;
    if (
      apiError.status !== 401 ||
      !originalRequest?.url?.startsWith('/admin/') ||
      !originalRequest.session ||
      originalRequest.session !== getSessionIdentity()
    ) {
      return Promise.reject(apiError);
    }
    if (!originalRequest.__authRetry) {
      const token = getAuthToken();
      const alreadyRefreshed = token && originalRequest.headers.Authorization !== `Bearer ${token}`;
      if (alreadyRefreshed || (await refreshAuthToken())) {
        originalRequest.__authRetry = true;
        return apiClient.request(originalRequest);
      }
    }
    if (originalRequest.session === getSessionIdentity()) {
      clearAuthToken();
      redirectAdminToLogin();
    }
    return Promise.reject(apiError);
  },
);

interface RetriableRequestConfig extends InternalAxiosRequestConfig {
  __authRetry?: boolean;
  session?: string | null;
}

function toApiRequestError(error: AxiosError<{ error?: string; message?: string }>) {
  const status = error.response?.status ?? 0;
  const responseMessage = error.response?.data?.error ?? error.response?.data?.message;
  const message = responseMessage ?? (status > 0 ? `请求失败 (${status})` : error.message);
  return new ApiRequestError(status, message);
}

function redirectAdminToLogin() {
  if (typeof window === 'undefined') return;

  const currentPath = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  const isAdminPage = window.location.pathname.startsWith('/admin');
  const isLoginPage = window.location.pathname === '/admin/login';
  if (!isAdminPage || isLoginPage) return;

  const redirect = encodeURIComponent(currentPath);
  window.location.replace(`/admin/login?redirect=${redirect}`);
}

async function refreshAuthToken() {
  const refreshToken = getRefreshToken();
  const session = getSessionIdentity();
  if (!refreshToken || !session) return null;
  if (pendingRefresh?.token === refreshToken) return pendingRefresh.result;

  const result = refreshClient
    .post<{ token: string; refreshToken: string }>('/auth/refresh', {
      refreshToken,
    })
    .then(({ data }) => {
      if (session !== getSessionIdentity()) return null;
      if (refreshToken === getRefreshToken()) saveTokens(data.token, data.refreshToken);
      return getAuthToken();
    })
    .catch(() =>
      session === getSessionIdentity() && refreshToken !== getRefreshToken()
        ? getAuthToken()
        : null,
    )
    .finally(() => {
      if (pendingRefresh?.result === result) pendingRefresh = undefined;
    });

  pendingRefresh = { token: refreshToken, result };
  return result;
}

export async function apiGet<T>(path: string): Promise<T> {
  const response = await apiClient.get<T>(path);
  return response.data;
}

export async function apiPost<T>(path: string, body?: unknown): Promise<T> {
  const response = await apiClient.post<T>(path, body);
  return response.data;
}

export async function apiPatch<T>(path: string, body?: unknown): Promise<T> {
  const response = await apiClient.patch<T>(path, body);
  return response.data;
}

export async function apiPut<T>(path: string, body?: unknown): Promise<T> {
  const response = await apiClient.put<T>(path, body);
  return response.data;
}

export async function apiDelete<T>(path: string): Promise<T> {
  const response = await apiClient.delete<T>(path);
  return response.data;
}

export { apiClient };
