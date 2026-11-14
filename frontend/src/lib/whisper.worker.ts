// Whisper in the browser, in a worker: transcribing does not freeze the screen.
//
// The model is downloaded from Hugging Face the FIRST time (and the browser
// caches it): hence the progress reports. WebGPU when there is one, else WASM.
// Grill Me chose to transcribe here and not on the server: the AI proxy does
// not accept audio, and a transcription service was one more key to maintain.
//
// transformers.js (and its ONNX runtime, ~27 MB of WASM) loads from jsDelivr
// on use, with the version pinned: bundled, the bundle — committed and inside
// the binary — grew 27 MB for an optional feature. The model comes from the
// network anyway. The npm package stays only for the types.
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
        // A GPU that is not enough (or an odd driver): WASM, slower and safe.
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
