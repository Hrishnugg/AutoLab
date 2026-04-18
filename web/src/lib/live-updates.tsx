import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { useQueryClient, type QueryKey } from '@tanstack/react-query';

export type LiveConnectionState = 'live' | 'reconnecting' | 'offline';

export interface LiveRef {
  kind: string;
  id: string;
}

interface LiveSubscribeMessage {
  type: 'subscribe';
  topics: string[];
  refs?: LiveRef[];
}

interface LiveUpdateMessage {
  type: 'update';
  id: string;
  at: string;
  topics: string[];
  refs?: LiveRef[];
  reason: string;
}

interface LiveHelloMessage {
  type: 'hello';
  at: string;
  topics: string[];
}

interface LiveRegistration {
  id: string;
  topics: string[];
  refs: LiveRef[];
  queryKeys: readonly QueryKey[];
  throttleMs: number;
  enabled: boolean;
}

interface LiveUpdatesContextValue {
  status: LiveConnectionState;
  lastUpdateAt: number | null;
  isVisible: boolean;
  register: (registration: LiveRegistration) => void;
  unregister: (id: string) => void;
  invalidateQueryKeys: (queryKeys: readonly QueryKey[]) => void;
}

const LiveUpdatesContext = createContext<LiveUpdatesContextValue | null>(null);
let liveRegistrationCounter = 0;

export interface UseLiveSubscriptionOptions {
  topics: string[];
  refs?: LiveRef[];
  queryKeys: readonly QueryKey[];
  enabled?: boolean;
  throttleMs?: number;
  fallbackIntervalMs?: number | false;
}

export function LiveUpdatesProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const socketRef = useRef<WebSocket | null>(null);
  const destroyedRef = useRef(false);
  const reconnectTimerRef = useRef<number | null>(null);
  const reconnectAttemptRef = useRef(0);
  const hasConnectedRef = useRef(false);
  const flushTimerRef = useRef<number | null>(null);
  const delayedEntryTimersRef = useRef(new Map<string, number>());
  const lastEntryInvalidatedAtRef = useRef(new Map<string, number>());
  const subscriptionsRef = useRef(new Map<string, LiveRegistration>());
  const pendingQueryKeysRef = useRef(new Map<string, QueryKey>());
  const hiddenDirtyQueryKeysRef = useRef(new Map<string, QueryKey>());
  // Stable handle used to recurse from `onclose` without self-referencing
  // `connect` inside its own useCallback body (which trips the react-compiler
  // "access before declared" rule and can snapshot stale closures).
  const connectRef = useRef<() => void>(() => {});
  const [subscriptionVersion, setSubscriptionVersion] = useState(0);
  const [status, setStatus] = useState<LiveConnectionState>(() => (
    typeof navigator !== 'undefined' && navigator.onLine ? 'reconnecting' : 'offline'
  ));
  const [lastUpdateAt, setLastUpdateAt] = useState<number | null>(null);
  const [isVisible, setIsVisible] = useState(() => (
    typeof document === 'undefined' ? true : document.visibilityState !== 'hidden'
  ));

  const invalidateQueryKeys = useCallback((queryKeys: readonly QueryKey[]) => {
    for (const queryKey of queryKeys) {
      queryClient.invalidateQueries({ queryKey });
    }
  }, [queryClient]);

  const flushQueuedInvalidations = useCallback(() => {
    if (flushTimerRef.current != null) {
      window.clearTimeout(flushTimerRef.current);
      flushTimerRef.current = null;
    }

    const keys = [...pendingQueryKeysRef.current.values()];
    pendingQueryKeysRef.current.clear();
    if (keys.length === 0) return;

    invalidateQueryKeys(keys);
    setLastUpdateAt(Date.now());
  }, [invalidateQueryKeys]);

  const scheduleFlush = useCallback(() => {
    if (flushTimerRef.current != null) return;
    flushTimerRef.current = window.setTimeout(() => {
      flushQueuedInvalidations();
    }, 500);
  }, [flushQueuedInvalidations]);

  const queueQueryKeys = useCallback((queryKeys: readonly QueryKey[]) => {
    for (const queryKey of queryKeys) {
      pendingQueryKeysRef.current.set(serializeQueryKey(queryKey), queryKey);
    }
    scheduleFlush();
  }, [scheduleFlush]);

  const queueHiddenQueryKeys = useCallback((queryKeys: readonly QueryKey[]) => {
    for (const queryKey of queryKeys) {
      hiddenDirtyQueryKeysRef.current.set(serializeQueryKey(queryKey), queryKey);
    }
  }, []);

  const collectActiveQueryKeys = useCallback(() => {
    const collected = new Map<string, QueryKey>();
    for (const registration of subscriptionsRef.current.values()) {
      if (!registration.enabled) continue;
      for (const queryKey of registration.queryKeys) {
        collected.set(serializeQueryKey(queryKey), queryKey);
      }
    }
    return [...collected.values()];
  }, []);

  const sendSubscribeMessage = useCallback(() => {
    const socket = socketRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN) return;

    const topics = new Set<string>();
    const refs = new Map<string, LiveRef>();
    for (const registration of subscriptionsRef.current.values()) {
      if (!registration.enabled) continue;
      for (const topic of registration.topics) {
        topics.add(topic);
      }
      for (const ref of registration.refs) {
        refs.set(`${ref.kind}:${ref.id}`, ref);
      }
    }

    const payload: LiveSubscribeMessage = {
      type: 'subscribe',
      topics: [...topics].sort(),
      refs: [...refs.values()].sort((left, right) => (
        left.kind === right.kind ? left.id.localeCompare(right.id) : left.kind.localeCompare(right.kind)
      )),
    };

    try {
      socket.send(JSON.stringify(payload));
    } catch {
      // Ignore transient send failures; reconnect and polling fallback will recover state.
    }
  }, []);

  const processUpdateMessage = useCallback((message: LiveUpdateMessage) => {
    const matchedRegistrations = [...subscriptionsRef.current.values()].filter((registration) => (
      registration.enabled && registrationMatchesUpdate(registration, message)
    ));

    if (matchedRegistrations.length === 0) {
      return;
    }

    const now = Date.now();
    for (const registration of matchedRegistrations) {
      const lastInvalidatedAt = lastEntryInvalidatedAtRef.current.get(registration.id) ?? 0;
      if (registration.throttleMs > 0 && now-lastInvalidatedAt < registration.throttleMs) {
        if (!delayedEntryTimersRef.current.has(registration.id)) {
          const delay = registration.throttleMs - (now - lastInvalidatedAt);
          const timer = window.setTimeout(() => {
            delayedEntryTimersRef.current.delete(registration.id);
            const currentRegistration = subscriptionsRef.current.get(registration.id);
            if (!currentRegistration || !currentRegistration.enabled) {
              return;
            }
            lastEntryInvalidatedAtRef.current.set(registration.id, Date.now());
            if (document.visibilityState === 'hidden') {
              queueHiddenQueryKeys(currentRegistration.queryKeys);
              return;
            }
            queueQueryKeys(currentRegistration.queryKeys);
          }, delay);
          delayedEntryTimersRef.current.set(registration.id, timer);
        }
        continue;
      }

      lastEntryInvalidatedAtRef.current.set(registration.id, now);
      if (document.visibilityState === 'hidden') {
        queueHiddenQueryKeys(registration.queryKeys);
        continue;
      }
      queueQueryKeys(registration.queryKeys);
    }
  }, [queueHiddenQueryKeys, queueQueryKeys]);

  const connect = useCallback(() => {
    if (typeof window === 'undefined' || typeof WebSocket === 'undefined') {
      setStatus('offline');
      return;
    }

    if (socketRef.current) {
      const previous = socketRef.current;
      socketRef.current = null;
      previous.onclose = null;
      previous.onerror = null;
      previous.onmessage = null;
      previous.onopen = null;
      previous.close();
    }

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/ws`);
    socketRef.current = socket;
    setStatus(navigator.onLine ? 'reconnecting' : 'offline');

    socket.onopen = () => {
      reconnectAttemptRef.current = 0;
      setStatus('live');
      sendSubscribeMessage();

      const activeQueryKeys = collectActiveQueryKeys();
      if (hasConnectedRef.current && activeQueryKeys.length > 0) {
        invalidateQueryKeys(activeQueryKeys);
      }
      hasConnectedRef.current = true;
    };

    socket.onmessage = (event) => {
      try {
        const message = JSON.parse(event.data) as LiveUpdateMessage | LiveHelloMessage;
        if (message.type === 'hello') {
          return;
        }
        if (message.type === 'update') {
          processUpdateMessage(message);
        }
      } catch {
        // Ignore malformed live payloads; REST refetch remains the source of truth.
      }
    };

    socket.onclose = () => {
      if (destroyedRef.current || socketRef.current !== socket) {
        return;
      }
      socketRef.current = null;
      if (!navigator.onLine) {
        setStatus('offline');
      } else {
        setStatus('reconnecting');
      }

      if (reconnectTimerRef.current != null) {
        window.clearTimeout(reconnectTimerRef.current);
      }

      const attempt = reconnectAttemptRef.current + 1;
      reconnectAttemptRef.current = attempt;
      const backoff = Math.min(30_000, 1_000 * (2 ** Math.min(attempt, 5)));
      const jitter = Math.floor(Math.random() * 300);
      reconnectTimerRef.current = window.setTimeout(() => {
        reconnectTimerRef.current = null;
        connectRef.current();
      }, backoff + jitter);
    };

    socket.onerror = () => {
      if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) {
        socket.close();
      }
    };
  }, [collectActiveQueryKeys, invalidateQueryKeys, processUpdateMessage, sendSubscribeMessage]);

  useEffect(() => {
    connectRef.current = connect;
  }, [connect]);

  useEffect(() => {
    destroyedRef.current = false;
    // connect() calls setStatus to reflect the socket handshake lifecycle;
    // that is intentional and cannot be deferred without flashing stale state.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    connect();

    return () => {
      destroyedRef.current = true;
      if (reconnectTimerRef.current != null) {
        window.clearTimeout(reconnectTimerRef.current);
      }
      if (flushTimerRef.current != null) {
        window.clearTimeout(flushTimerRef.current);
      }
      for (const timer of delayedEntryTimersRef.current.values()) {
        window.clearTimeout(timer);
      }
      delayedEntryTimersRef.current.clear();
      if (socketRef.current) {
        socketRef.current.onclose = null;
        socketRef.current.onerror = null;
        socketRef.current.onmessage = null;
        socketRef.current.onopen = null;
        socketRef.current.close();
      }
      socketRef.current = null;
    };
  }, [connect]);

  useEffect(() => {
    sendSubscribeMessage();
  }, [sendSubscribeMessage, subscriptionVersion]);

  useEffect(() => {
    const handleVisibilityChange = () => {
      const visible = document.visibilityState !== 'hidden';
      setIsVisible(visible);
      if (!visible) return;

      const dirtyQueryKeys = [...hiddenDirtyQueryKeysRef.current.values()];
      hiddenDirtyQueryKeysRef.current.clear();
      if (dirtyQueryKeys.length > 0) {
        invalidateQueryKeys(dirtyQueryKeys);
        setLastUpdateAt(Date.now());
      }
    };

    const handleOffline = () => setStatus('offline');
    const handleOnline = () => {
      if (socketRef.current == null || socketRef.current.readyState === WebSocket.CLOSED) {
        connect();
      }
    };

    document.addEventListener('visibilitychange', handleVisibilityChange);
    window.addEventListener('offline', handleOffline);
    window.addEventListener('online', handleOnline);
    return () => {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
      window.removeEventListener('offline', handleOffline);
      window.removeEventListener('online', handleOnline);
    };
  }, [connect, invalidateQueryKeys]);

  const register = useCallback((registration: LiveRegistration) => {
    subscriptionsRef.current.set(registration.id, registration);
    setSubscriptionVersion((version) => version + 1);
  }, []);

  const unregister = useCallback((id: string) => {
    subscriptionsRef.current.delete(id);
    const delayedTimer = delayedEntryTimersRef.current.get(id);
    if (delayedTimer != null) {
      window.clearTimeout(delayedTimer);
      delayedEntryTimersRef.current.delete(id);
    }
    setSubscriptionVersion((version) => version + 1);
  }, []);

  const value = useMemo<LiveUpdatesContextValue>(() => ({
    status,
    lastUpdateAt,
    isVisible,
    register,
    unregister,
    invalidateQueryKeys,
  }), [invalidateQueryKeys, isVisible, lastUpdateAt, register, status, unregister]);

  return (
    <LiveUpdatesContext.Provider value={value}>
      {children}
    </LiveUpdatesContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useLiveSubscription(options: UseLiveSubscriptionOptions) {
  const context = useLiveUpdates();
  const registrationIdRef = useRef(`live-${++liveRegistrationCounter}`);

  const normalizedTopics = useMemo(() => normalizeTopics(options.topics), [options.topics]);
  const normalizedRefs = useMemo(() => normalizeRefs(options.refs ?? []), [options.refs]);
  const normalizedQueryKeys = useMemo(() => (
    dedupeQueryKeys(options.queryKeys)
  ), [options.queryKeys]);
  const enabled = options.enabled ?? true;
  const fallbackIntervalMs = options.fallbackIntervalMs ?? false;

  if (import.meta.env.DEV) {
    if (normalizedTopics.length === 0 && normalizedRefs.length === 0) {
      console.warn('[useLiveSubscription] empty topics and refs — this subscription will never fire');
    }
    if (normalizedQueryKeys.length === 0) {
      console.warn('[useLiveSubscription] empty queryKeys — live events will not invalidate any React Query cache');
    }
  }

  useEffect(() => {
    context.register({
      id: registrationIdRef.current,
      topics: normalizedTopics,
      refs: normalizedRefs,
      queryKeys: normalizedQueryKeys,
      throttleMs: options.throttleMs ?? 0,
      enabled,
    });

    return () => {
      context.unregister(registrationIdRef.current);
    };
  }, [context, enabled, normalizedQueryKeys, normalizedRefs, normalizedTopics, options.throttleMs]);

  useEffect(() => {
    if (!enabled || context.status === 'live' || !context.isVisible || !fallbackIntervalMs) {
      return;
    }

    const interval = window.setInterval(() => {
      context.invalidateQueryKeys(normalizedQueryKeys);
    }, fallbackIntervalMs);

    return () => {
      window.clearInterval(interval);
    };
  }, [context, enabled, fallbackIntervalMs, normalizedQueryKeys]);

  return {
    status: context.status,
    lastUpdateAt: context.lastUpdateAt,
    isLive: context.status === 'live',
  };
}

// eslint-disable-next-line react-refresh/only-export-components
export function useLiveStatus() {
  const context = useLiveUpdates();
  return {
    status: context.status,
    lastUpdateAt: context.lastUpdateAt,
    isVisible: context.isVisible,
  };
}

function useLiveUpdates() {
  const context = useContext(LiveUpdatesContext);
  if (!context) {
    throw new Error('Live updates context is not available');
  }
  return context;
}

function registrationMatchesUpdate(registration: LiveRegistration, message: LiveUpdateMessage): boolean {
  if (registration.topics.some((topic) => message.topics.includes(topic))) {
    return true;
  }

  if (!message.refs || message.refs.length === 0) {
    return false;
  }

  return registration.refs.some((ref) => (
    message.refs?.some((messageRef) => messageRef.kind === ref.kind && messageRef.id === ref.id)
  ));
}

function normalizeTopics(topics: string[]) {
  return [...new Set(topics.map((topic) => topic.trim()).filter(Boolean))].sort();
}

function normalizeRefs(refs: LiveRef[]) {
  const seen = new Map<string, LiveRef>();
  for (const ref of refs) {
    const kind = ref.kind.trim();
    const id = ref.id.trim();
    if (!kind || !id) continue;
    seen.set(`${kind}:${id}`, { kind, id });
  }
  return [...seen.values()].sort((left, right) => (
    left.kind === right.kind ? left.id.localeCompare(right.id) : left.kind.localeCompare(right.kind)
  ));
}

function dedupeQueryKeys(queryKeys: readonly QueryKey[]) {
  const seen = new Map<string, QueryKey>();
  for (const queryKey of queryKeys) {
    seen.set(serializeQueryKey(queryKey), queryKey);
  }
  return [...seen.values()];
}

function serializeQueryKey(queryKey: QueryKey) {
  return JSON.stringify(queryKey);
}
