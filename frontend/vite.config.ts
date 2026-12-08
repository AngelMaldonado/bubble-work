import { defineConfig, type Plugin, type ProxyOptions } from 'vite';
import tailwindcss from '@tailwindcss/vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';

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

// The service worker (pwa/sw.js), written into the build as /sw.js with this
// build's version, a hash of the worker and of everything the build emitted,
// so a new build is a new cache. It keeps the offline page, its icon, and the entry's own files from
// the start; the rest of /assets/ as it is first fetched.
function pwaWorker(): Plugin {
  return {
    name: 'bubble-pwa-worker',
    apply: 'build',
    generateBundle(_, bundle) {
      const template = readFileSync(new URL('./pwa/sw.js', import.meta.url), 'utf8');
      const files = Object.keys(bundle).sort();
      const version = createHash('sha256').update(template).update(files.join('\n')).digest('hex').slice(0, 12);
      const entry = Object.values(bundle).flatMap((f) =>
        f.type === 'chunk' && f.isEntry ? [f.fileName, ...(f.viteMetadata?.importedCss ?? [])] : [],
      );
      const precache = ['/offline.html', '/icons/icon-192.png', ...entry.map((f) => `/${f}`)];
      const source = template
        .replace('__VERSION__', version)
        .replace('__PRECACHE__', JSON.stringify(precache));
      this.emitFile({ type: 'asset', fileName: 'sw.js', source });
    },
  };
}

export default defineConfig({
  plugins: [tailwindcss(), svelte(), pwaWorker()],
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
