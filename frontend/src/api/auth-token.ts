const AUTH_TOKEN_KEY = 'rendering-cms-token';
const AUTH_REFRESH_TOKEN_KEY = 'rendering-cms-refresh-token';
const AUTH_USER_KEY = 'rendering-cms-user';

export interface AuthUser {
  userId: string;
  email: string;
  name: string;
  role: 'admin' | 'editor' | string;
}

const sessionChange = 'cms-session-change';
const sessionKey = 'rendering-cms-session';
interface StoredSession {
  id: string;
  user: AuthUser;
  token: string;
  refreshToken: string;
}

function readSession(): StoredSession | null {
  const raw = window.localStorage.getItem(sessionKey);
  if (!raw) return null;
  try {
    const value = JSON.parse(raw);
    return value?.id && value.token && value.refreshToken && value.user ? value : null;
  } catch {
    return null;
  }
}

export function getSessionIdentity() {
  const current = readSession();
  if (current) return current.id;
  if (!window.localStorage.getItem(AUTH_TOKEN_KEY)) return null;
  return 'stored:' + (window.localStorage.getItem(AUTH_USER_KEY) ?? 'authenticated');
}

export function subscribeToSession(notify: () => void) {
  const onStorage = (event: StorageEvent) => {
    if (
      event.storageArea === window.localStorage &&
      (event.key === null ||
        event.key === sessionKey ||
        event.key === AUTH_TOKEN_KEY ||
        event.key === AUTH_USER_KEY)
    ) {
      notify();
    }
  };
  window.addEventListener('storage', onStorage);
  window.addEventListener(sessionChange, notify);
  return () => {
    window.removeEventListener('storage', onStorage);
    window.removeEventListener(sessionChange, notify);
  };
}

export function saveTokens(token: string, refreshToken: string) {
  const current = readSession();
  if (current) {
    window.localStorage.setItem(sessionKey, JSON.stringify({ ...current, token, refreshToken }));
    return;
  }
  window.localStorage.setItem(AUTH_REFRESH_TOKEN_KEY, refreshToken);
  window.localStorage.setItem(AUTH_TOKEN_KEY, token);
}

export function startSession(token: string, refreshToken: string, user: AuthUser) {
  const id = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-');
  window.localStorage.setItem(sessionKey, JSON.stringify({ id, user, token, refreshToken }));
  clearSeparateKeys();
  window.dispatchEvent(new Event(sessionChange));
}

function clearSeparateKeys() {
  window.localStorage.removeItem(AUTH_TOKEN_KEY);
  window.localStorage.removeItem(AUTH_REFRESH_TOKEN_KEY);
  window.localStorage.removeItem(AUTH_USER_KEY);
}

export function clearAuthToken() {
  clearSeparateKeys();
  window.localStorage.removeItem(sessionKey);
  window.dispatchEvent(new Event(sessionChange));
}

export function getAuthToken() {
  return readSession()?.token ?? window.localStorage.getItem(AUTH_TOKEN_KEY);
}

export function getRefreshToken() {
  return readSession()?.refreshToken ?? window.localStorage.getItem(AUTH_REFRESH_TOKEN_KEY);
}

export function getAuthUser(): AuthUser | null {
  const current = readSession();
  if (current) return current.user;
  const value = window.localStorage.getItem(AUTH_USER_KEY);
  if (!value) return null;

  try {
    return JSON.parse(value) as AuthUser;
  } catch {
    window.localStorage.removeItem(AUTH_USER_KEY);
    return null;
  }
}
