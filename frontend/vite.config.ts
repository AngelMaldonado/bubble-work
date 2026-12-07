import { defineConfig, type ProxyOptions } from 'vite';
import tailwindcss from '@tailwindcss/vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// In development vite serves the UI and proxies everything else to a running
// `bubble serve`, so there is one origin in both worlds and nothing needs CORS.
const backend = process.env.BUBBLE_DEV_BACKEND || 'http://127.0.0.1:8090';

// The proxy rewrites Host to the backend's. Behind `just dev tunnel` the
// server must still see the public host, or the URLs it hands out (a GitHub
// webhook's) point back to localhost: it reads X-Forwarded-Host.
const TUNNEL = '.trycloudflare.com';
const to: ProxyOptions = {
  target: backend,
  changeOrigin: true,
  configure: (proxy) => proxy.on('proxyReq', (out, req) => {
    const host = req.headers.host ?? '';
    if (host.endsWith(TUNNEL)) out.setHeader('X-Forwarded-Host', host);
  }),
};

export default defineConfig({
  plugins: [tailwindcss(), svelte()],
  build: {
    // Straight into web/dist, which `//go:embed all:dist` picks up. The bundle is
    // committed so a plain `go build` never needs a JS toolchain.
    outDir: '../web/dist',
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    // `just dev tunnel` serves this through a Cloudflare quick tunnel.
    allowedHosts: [TUNNEL],
    proxy: {
      '/api': to, '/mcp': to, '/skill/': to,
      '^/bw/(?:download/|SHA256SUMS$|BubbleBar\\.zip$|install$)': to,
    },
  },
});
