// Whisper en el navegador, en un worker: transcribir no congela la pantalla.
//
// El modelo se baja de Hugging Face la PRIMERA vez (y el navegador lo guarda en
// su caché): por eso se avisa del progreso. WebGPU cuando hay, y si no, WASM.
// Grill Me decidió transcribir aquí y no en el servidor: el proxy de la IA no
// acepta audio, y un servicio de transcripción era otra clave que mantener.
//
// transformers.js (y su runtime de ONNX, ~27 MB de WASM) se carga de jsDelivr
// al usarse, con la versión fijada: empaquetado, el bundle —que va commiteado
// y dentro del binario— crecía 27 MB por una función opcional. El modelo ya
// viene de la red de todos modos. El paquete npm queda sólo para los tipos.
import type * as Transformers from '@huggingface/transformers';
import type { AutomaticSpeechRecognitionPipeline } from '@huggingface/transformers';

const LIB = 'https://cdn.jsdelivr.net/npm/@huggingface/transformers@4.3.2';
let lib: Promise<typeof Transformers> | null = null;
function transformers(): Promise<typeof Transformers> {
  lib ??= (import(/* @vite-ignore */ LIB) as Promise<typeof Transformers>).then((t) => {
    t.env.allowLocalModels = false;
    return t;
  });
  lib.catch(() => (lib = null));
  return lib;
}

const MODEL = 'onnx-community/whisper-base';

type In = { id: number; audio: Float32Array; language?: string };

let asr: Promise<AutomaticSpeechRecognitionPipeline> | null = null;

async function hasGPU(): Promise<boolean> {
  const gpu = (navigator as Navigator & { gpu?: { requestAdapter(): Promise<unknown> } }).gpu;
  if (!gpu) return false;
  try {
    return !!(await gpu.requestAdapter());
  } catch {
    return false;
  }
}

function load(progress: (p: unknown) => void): Promise<AutomaticSpeechRecognitionPipeline> {
  if (asr) return asr;
  asr = (async () => {
    const { pipeline } = await transformers();
    const opts = { progress_callback: progress };
    if (await hasGPU()) {
      try {
        return (await pipeline('automatic-speech-recognition', MODEL, {
          ...opts, device: 'webgpu', dtype: { encoder_model: 'fp32', decoder_model_merged: 'q4' },
        })) as AutomaticSpeechRecognitionPipeline;
      } catch {
        // Una GPU que no alcanza (o un controlador raro): WASM, más lento y seguro.
      }
    }
    return (await pipeline('automatic-speech-recognition', MODEL, {
      ...opts, device: 'wasm', dtype: 'q8',
    })) as AutomaticSpeechRecognitionPipeline;
  })();
  asr.catch(() => (asr = null));
  return asr;
}

self.onmessage = async (e: MessageEvent<In>) => {
  const { id, audio, language = 'spanish' } = e.data;
  try {
    const t = await load((p) => self.postMessage({ id, type: 'progress', p }));
    self.postMessage({ id, type: 'transcribing' });
    const out = await t(audio, { language, task: 'transcribe', chunk_length_s: 30, stride_length_s: 5 });
    const text = (Array.isArray(out) ? out.map((o) => o.text).join(' ') : out.text).trim();
    self.postMessage({ id, type: 'done', text });
  } catch (err) {
    self.postMessage({ id, type: 'error', message: err instanceof Error ? err.message : String(err) });
  }
};
