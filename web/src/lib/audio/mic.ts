// Microphone access and recording for the record dialog.

import { audioContext } from './process';

export interface Mic {
  stream: MediaStream;
  /** The device actually used (a "default" request resolves to a real one). */
  deviceId: string;
  /** Current peak level, 0–1. Call once per animation frame. */
  level(): number;
  close(): void;
}

/** Asks for the microphone (the browser prompts the first time). */
export async function openMic(deviceId?: string): Promise<Mic> {
  if (!navigator.mediaDevices?.getUserMedia) {
    throw new Error('This browser cannot record audio here. Open the app at http://localhost.');
  }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: {
        deviceId: deviceId ? { exact: deviceId } : undefined,
        channelCount: 1,
        // Echo cancellation makes voices sound thin; nothing plays while recording.
        echoCancellation: false,
        noiseSuppression: true,
        autoGainControl: false,
      },
    });
  } catch (e) {
    const name = (e as DOMException).name;
    if (name === 'NotAllowedError' || name === 'SecurityError') {
      throw new Error('Microphone access is blocked. Allow it for this page in your browser settings, then try again.');
    }
    if (name === 'NotFoundError' || name === 'OverconstrainedError') {
      throw new Error('No microphone found. Connect one and try again.');
    }
    throw new Error(`The microphone could not be started (${name || e}).`);
  }

  const ctx = audioContext();
  await ctx.resume();
  const source = ctx.createMediaStreamSource(stream);
  const analyser = ctx.createAnalyser();
  analyser.fftSize = 2048;
  source.connect(analyser); // not to the speakers
  const buf = new Float32Array(analyser.fftSize);

  return {
    stream,
    deviceId: stream.getAudioTracks()[0]?.getSettings().deviceId ?? deviceId ?? '',
    level() {
      analyser.getFloatTimeDomainData(buf);
      let p = 0;
      for (const s of buf) p = Math.max(p, Math.abs(s));
      return Math.min(1, p);
    },
    close() {
      source.disconnect();
      for (const t of stream.getTracks()) t.stop();
    },
  };
}

/** Audio inputs; names are only known once microphone access was granted. */
export async function listMics(): Promise<MediaDeviceInfo[]> {
  const devices = await navigator.mediaDevices.enumerateDevices();
  return devices.filter((d) => d.kind === 'audioinput' && d.deviceId);
}

export interface Recording {
  /** Stops and returns the recorded audio (in the browser's format, e.g. WebM or MP4). */
  stop(): Promise<Blob>;
  /** Stops and throws the audio away. */
  cancel(): void;
}

export function record(stream: MediaStream): Recording {
  const recorder = new MediaRecorder(stream);
  const chunks: Blob[] = [];
  recorder.ondataavailable = (e) => {
    if (e.data.size > 0) chunks.push(e.data);
  };
  recorder.start();
  return {
    stop() {
      return new Promise((resolve, reject) => {
        recorder.onstop = () => resolve(new Blob(chunks, { type: recorder.mimeType }));
        recorder.onerror = () => reject(new Error('Recording failed.'));
        if (recorder.state === 'inactive') resolve(new Blob(chunks, { type: recorder.mimeType }));
        else recorder.stop();
      });
    },
    cancel() {
      recorder.ondataavailable = null;
      if (recorder.state !== 'inactive') recorder.stop();
    },
  };
}

/** Plays part of a clip once; returns a function that stops it early. */
export function playClip(
  samples: Float32Array,
  sampleRate: number,
  from: number,
  to: number,
  onended: () => void,
): () => void {
  const ctx = audioContext();
  ctx.resume();
  const buffer = ctx.createBuffer(1, Math.max(1, to - from), sampleRate);
  buffer.copyToChannel(samples.subarray(from, to) as Float32Array<ArrayBuffer>, 0);
  const node = ctx.createBufferSource();
  node.buffer = buffer;
  node.connect(ctx.destination);
  node.onended = onended;
  node.start();
  return () => {
    node.onended = null;
    try {
      node.stop();
    } catch {
      // already stopped
    }
  };
}
