// Transcribir una nota de voz en el navegador (ver whisper.worker.ts).
//
// El audio se decodifica aquí, en el hilo de la página, porque `AudioContext`
// no existe en un worker: a 16 kHz y en mono, que es lo que Whisper espera.
// El worker se crea la primera vez y se queda: el modelo cargado es lo caro.

export type Progress =
  | { stage: 'model'; pct: number } // bajando el modelo (sólo la primera vez)
  | { stage: 'transcribing' };

let worker: Worker | null = null;
let seq = 0;
const waiting = new Map<number, {
  ok: (t: string) => void; fail: (e: Error) => void; progress?: (p: Progress) => void;
  files: Map<string, { loaded: number; total: number }>;
}>();

function boot(): Worker {
  if (worker) return worker;
  worker = new Worker(new URL('./whisper.worker.ts', import.meta.url), { type: 'module' });
  worker.onmessage = (e: MessageEvent<{ id: number; type: string; text?: string; message?: string; p?: any }>) => {
    const w = waiting.get(e.data.id);
    if (!w) return;
    switch (e.data.type) {
      case 'progress': {
        const p = e.data.p;
        // Una línea por archivo del modelo; el porcentaje es de todos juntos.
        if (p?.status === 'progress' && p.file && p.total) {
          w.files.set(p.file, { loaded: p.loaded ?? 0, total: p.total });
          let loaded = 0, total = 0;
          for (const f of w.files.values()) { loaded += f.loaded; total += f.total; }
          w.progress?.({ stage: 'model', pct: total ? Math.round((loaded / total) * 100) : 0 });
        }
        break;
      }
      case 'transcribing':
        w.progress?.({ stage: 'transcribing' });
        break;
      case 'done':
        waiting.delete(e.data.id);
        w.ok(e.data.text ?? '');
        break;
      case 'error':
        waiting.delete(e.data.id);
        w.fail(new Error(e.data.message || 'no se pudo transcribir'));
        break;
    }
  };
  worker.onerror = (e) => {
    for (const [id, w] of waiting) { waiting.delete(id); w.fail(new Error(e.message || 'el transcriptor se cayó')); }
    worker = null;
  };
  return worker;
}

/** El audio a 16 kHz y en un canal. */
async function decode(blob: Blob): Promise<Float32Array> {
  const ctx = new AudioContext({ sampleRate: 16000 });
  try {
    const buf = await ctx.decodeAudioData(await blob.arrayBuffer());
    // Una copia: el canal es memoria del AudioBuffer y no se puede transferir.
    if (buf.numberOfChannels === 1) return new Float32Array(buf.getChannelData(0));
    const a = buf.getChannelData(0), b = buf.getChannelData(1);
    const out = new Float32Array(a.length);
    for (let i = 0; i < a.length; i++) out[i] = (a[i] + b[i]) / 2;
    return out;
  } catch {
    throw new Error('el navegador no pudo leer este audio');
  } finally {
    void ctx.close();
  }
}

export async function transcribe(blob: Blob, progress?: (p: Progress) => void): Promise<string> {
  const audio = await decode(blob);
  const w = boot();
  const id = ++seq;
  return new Promise((ok, fail) => {
    waiting.set(id, { ok, fail, progress, files: new Map() });
    w.postMessage({ id, audio }, [audio.buffer]);
  });
}
