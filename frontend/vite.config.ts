/// <reference types="vitest/config" />
import { request as httpRequest, type IncomingMessage, type ServerResponse } from 'node:http';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { VitePWA } from 'vite-plugin-pwa';
import { defineConfig, type Plugin } from 'vite';

// The backend the dev server talks to; override with CARDS_DEV_API.
const API_TARGET = new URL(process.env.CARDS_DEV_API ?? 'http://127.0.0.1:8620');

const DAV_METHODS = new Set([
  'PROPFIND',
  'PROPPATCH',
  'REPORT',
  'MKCALENDAR',
  'MKCOL',
  'MOVE',
  'COPY',
  'LOCK',
  'UNLOCK',
]);

// Forwards one request to the backend as is, including its body.
function forward(req: IncomingMessage, res: ServerResponse): void {
  const upstream = httpRequest(
    {
      host: API_TARGET.hostname,
      port: API_TARGET.port || 80,
      path: req.url,
      method: req.method,
      headers: { ...req.headers, host: API_TARGET.host },
    },
    (response) => {
      res.writeHead(response.statusCode ?? 502, response.headers);
      response.pipe(res);
    },
  );
  upstream.on('error', () => {
    if (!res.headersSent) res.writeHead(502, { 'Content-Type': 'text/plain' });
    res.end('Backend is unreachable. Is `cards serve` running?');
  });
  req.pipe(upstream);
}

// iOS starts CalDAV discovery with PROPFIND on the site root. In development the
// root belongs to the dev server, so WebDAV requests there are handed to the backend.
function davRootProxy(): Plugin {
  return {
    name: 'cards:dav-root-proxy',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = req.url ?? '';
        const atRoot = path === '/' || path.startsWith('/?');
        if ((atRoot || path.startsWith('/.well-known/')) && DAV_METHODS.has(req.method ?? '')) {
          forward(req, res);
          return;
        }
        next();
      });
    },
  };
}

export default defineConfig({
  plugins: [
    react(),
    davRootProxy(),
    VitePWA({
      registerType: 'prompt',
      includeAssets: ['icons/favicon.svg'],
      manifest: {
        id: '/',
        name: 'Cards',
        short_name: 'Cards',
        description: 'Family kanban board with a calendar',
        lang: 'ru',
        start_url: '/',
        scope: '/',
        display: 'standalone',
        background_color: '#ffffff',
        theme_color: '#228be6',
        icons: [
          { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' },
          { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png' },
          {
            src: '/icons/icon-maskable-512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'maskable',
          },
        ],
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,png,svg,woff2}'],
        // API and CalDAV responses are never cached and never fall back to the SPA shell.
        navigateFallbackDenylist: [/^\/api\//, /^\/caldav/, /^\/.well-known\//],
        runtimeCaching: [
          {
            urlPattern: ({ url }) => /^\/(api|caldav|\.well-known)\//.test(url.pathname),
            handler: 'NetworkOnly',
          },
        ],
      },
      devOptions: { enabled: false },
    }),
  ],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 3000,
    proxy: {
      '/api': { target: API_TARGET.origin, changeOrigin: true },
      '/caldav': { target: API_TARGET.origin, changeOrigin: true },
      '/.well-known': { target: API_TARGET.origin, changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    // A test finds an element by the class of its module; the name must be the same in the test and in the page.
    css: { include: [/\.module\.css$/], modules: { classNameStrategy: 'non-scoped' } },
  },
});
