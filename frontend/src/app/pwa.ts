import { create } from 'zustand';

type PwaState = {
  /** A new service worker is installed and waiting; the user can reload into it. */
  needRefresh: boolean;
  /** The app shell is cached and works offline. */
  offlineReady: boolean;
  dismiss: () => void;
};

export const usePwaStore = create<PwaState>((set) => ({
  needRefresh: false,
  offlineReady: false,
  dismiss: () => set({ needRefresh: false, offlineReady: false }),
}));

// Activates the waiting service worker and reloads; set once it is registered.
let activateUpdate: (() => Promise<void>) | null = null;

export async function updateNow(): Promise<void> {
  await activateUpdate?.();
}

/** Registers the service worker in production builds; does nothing in development and tests. */
export async function registerServiceWorker(): Promise<void> {
  if (!import.meta.env.PROD) return;
  const { registerSW } = await import('virtual:pwa-register');
  activateUpdate = registerSW({
    immediate: true,
    onNeedRefresh: () => usePwaStore.setState({ needRefresh: true }),
    onOfflineReady: () => usePwaStore.setState({ offlineReady: true }),
  });
}
