import type {
  DigestWindow,
  NotificationCategory,
  NotificationListResponse,
  NotificationPreferences,
  Severity,
} from '../lib/notification-types';
import { authHeaders, fetchWithAuth } from '../lib/authToken';

/**
 * Server-driven metadata for the notification settings surfaces. Sourcing the
 * category and window lists from the backend keeps the UI from carrying
 * a hand-maintained copy that can drift from notification.AllCategories etc.
 */
export interface NotificationMetadata {
  categories: NotificationCategory[];
  digestWindows: DigestWindow[];
  severities: Severity[];
}

const NOTIFICATION_MESSAGE_EVENT = 'arcanum:notification-message';

export interface NotificationSocketMessage {
  type: string;
  data: unknown;
}

const API_BASE = '/api';

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetchWithAuth(`${API_BASE}${path}`, {
    headers: authHeaders(),
    ...options,
  });
  if (!res.ok) {
    const body = await res.text().catch(() => '');
    throw new Error(body || `Request failed: ${res.status}`);
  }
  // 204 No Content
  if (res.status === 204) return undefined as unknown as T;
  return res.json();
}

export function emitNotificationMessage(message: NotificationSocketMessage): void {
  globalThis.dispatchEvent(new CustomEvent<NotificationSocketMessage>(NOTIFICATION_MESSAGE_EVENT, {
    detail: message,
  }));
}

export function subscribeToNotificationMessages(
  listener: (message: NotificationSocketMessage) => void,
): () => void {
  const handleMessage = (event: Event) => {
    const customEvent = event as CustomEvent<NotificationSocketMessage>;
    listener(customEvent.detail);
  };

  globalThis.addEventListener(NOTIFICATION_MESSAGE_EVENT, handleMessage);
  return () => globalThis.removeEventListener(NOTIFICATION_MESSAGE_EVENT, handleMessage);
}

// --- Notification REST endpoints ---

export async function listNotifications(params?: {
  category?: string;
  read?: boolean;
  limit?: number;
  offset?: number;
}): Promise<NotificationListResponse> {
  const qs = new URLSearchParams();
  if (params?.category) qs.set('category', params.category);
  if (params?.read !== undefined) qs.set('read', String(params.read));
  if (params?.limit !== undefined) qs.set('limit', String(params.limit));
  if (params?.offset !== undefined) qs.set('offset', String(params.offset));
  const query = qs.toString();
  const querySuffix = query ? `?${query}` : '';
  return request<NotificationListResponse>(`/notifications${querySuffix}`);
}

export async function markNotificationsRead(ids: string[]): Promise<void> {
  await request<void>('/notifications/read', {
    method: 'POST',
    body: JSON.stringify({ ids }),
  });
}

export async function markAllNotificationsRead(): Promise<void> {
  await request<void>('/notifications/read-all', { method: 'POST' });
}

export async function deleteNotifications(ids: string[]): Promise<void> {
  await request<void>('/notifications', {
    method: 'DELETE',
    body: JSON.stringify({ ids }),
  });
}

export async function getUnreadCount(): Promise<number> {
  const data = await request<{ count: number }>('/notifications/unread-count');
  return data.count;
}

export async function getNotificationPreferences(): Promise<NotificationPreferences> {
  return request<NotificationPreferences>('/notifications/preferences');
}

export async function getNotificationMetadata(): Promise<NotificationMetadata> {
  return request<NotificationMetadata>('/notifications/metadata');
}

export async function updateNotificationPreferences(
  prefs: NotificationPreferences,
): Promise<NotificationPreferences> {
  return request<NotificationPreferences>('/notifications/preferences', {
    method: 'PUT',
    body: JSON.stringify(prefs),
  });
}

/** What the current preferences would do with a notification in this category. */
export interface TestNotificationResult {
  delivered: boolean;
  desktop: boolean;
  digested: boolean;
}

export async function sendTestNotification(
  category: NotificationCategory,
): Promise<TestNotificationResult> {
  return request<TestNotificationResult>('/notifications/test', {
    method: 'POST',
    body: JSON.stringify({ category }),
  });
}
