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

// iOS starts CalDAV discovery with PROPFIND on the site root and asks OPTIONS
// about the server. In development the root belongs to the dev server, so the
// requests of a calendar application are handed to the backend.
//
// The CORS middleware of the dev server answers every OPTIONS itself and runs
// before this one; it is asked below to pass them on instead. They are answered
// here the way it would, with the headers it has set, except for the OPTIONS a
// calendar application sends: a browser announces its own with a header.
function davRootProxy(): Plugin {
  return {
    name: 'cards:dav-root-proxy',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = req.url ?? '';
        const method = req.method ?? '';
        const atCalDAV =
          path === '/' ||
          path.startsWith('/?') ||
          path === '/caldav' ||
          path.startsWith('/caldav/') ||
          path.startsWith('/.well-known/');
        if (method === 'OPTIONS') {
          if (atCalDAV && !('access-control-request-method' in req.headers)) {
            forward(req, res);
          } else {
            res.writeHead(204, { 'Content-Length': '0' }).end();
          }
          return;
        }
        if (atCalDAV && DAV_METHODS.has(method)) {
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
    cors: { preflightContinue: true },
    proxy: {
      '/api': { target: API_TARGET.origin, changeOrigin: true },
      '/caldav': { target: API_TARGET.origin, changeOrigin: true },
      '/.well-known': { target: API_TARGET.origin, changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
    rolldownOptions: {
      output: {
        // The libraries come in pieces of their own: a piece changes with a
        // release of its library, not with every change of the app, and stays
        // in the cache of a phone in between.
        codeSplitting: {
          groups: [
            { name: 'react', test: /node_modules[\\/](react|react-dom|react-router|scheduler)[\\/]/ },
            { name: 'mantine', test: /node_modules[\\/]@mantine[\\/]/ },
            {
              name: 'schedule',
              test: /node_modules[\\/](@mantine[\\/]schedule|rrule|rrule-go)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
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
