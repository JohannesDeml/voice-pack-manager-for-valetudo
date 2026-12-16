<script lang="ts">
  // Records a replacement for one sound: ready (pick microphone, listen to
  // the original) → recording → trim once → save. Recordings can't be edited
  // later; recording again is the way to change them.
  import { untrack } from 'svelte';
  import Icon from './Icon.svelte';
  import { type Bounds, findSoundBounds, waveform } from '../lib/audio/dsp';
  import { listMics, type Mic, openMic, playClip, record, type Recording } from '../lib/audio/mic';
  import { type Clip, decode } from '../lib/audio/process';
  import { formatRate } from '../lib/format';
  import { player, stopPlayback, togglePlay } from '../lib/state.svelte';

  let {
    title,
    soundName,
    sampleRate,
    originalUrl,
    onsave,
    onclose,
  }: {
    title: string;
    soundName: string;
    sampleRate: number;
    /** The sound being replaced, to listen to first. */
    originalUrl: string;
    /** Converts and uploads; throws to keep the dialog open with the error. */
    onsave: (clip: Clip, trim: Bounds) => Promise<void>;
    onclose: () => void;
  } = $props();

  const MAX_SECONDS = 30;
  const BARS = 120;
  const MIN_SELECTION = 0.1; // seconds

  type Step = 'ready' | 'recording' | 'trim';
  let step = $state<Step>('ready');
  let error = $state('');
  let saving = $state(false);

  let dialog: HTMLDialogElement;
  let canvas = $state<HTMLCanvasElement>();

  // Microphone
  let mic = $state.raw<Mic | null>(null);
  let mics = $state<MediaDeviceInfo[]>([]);
  let deviceId = $state('');
  let level = $state(0);
  let starting = $state(false);

  // Recording
  let recording: Recording | null = null;
  let startedAt = 0;
  let elapsed = $state(0);
  let live: number[] = [];
  let livePeak = 0;
  let lastBar = 0;

  // Trim
  let clip = $state<Clip | null>(null);
  let bars = $state<number[]>([]);
  let startMs = $state(0);
  let endMs = $state(0);
  let stopSelection: (() => void) | null = null;
  let playingSelection = $state(false);

  const totalMs = $derived(clip ? Math.floor((1000 * clip.samples.length) / clip.sampleRate) : 0);
  const selection = $derived<Bounds>(
    clip
      ? {
          start: Math.round((startMs / 1000) * clip.sampleRate),
          end: Math.min(clip.samples.length, Math.round((endMs / 1000) * clip.sampleRate)),
        }
      : { start: 0, end: 0 },
  );
  const originalActive = $derived(player.src === originalUrl && player.playing);

  let frame = 0;
  function loop() {
    if (mic) {
      const l = mic.level();
      level = l;
      if (step === 'recording') {
        const now = performance.now();
        elapsed = (now - startedAt) / 1000;
        livePeak = Math.max(livePeak, l);
        if (now - lastBar >= 50) {
          live.push(livePeak);
          if (live.length > BARS) live.shift();
          livePeak = 0;
          lastBar = now;
          draw(live, null);
        }
        if (elapsed >= MAX_SECONDS) stop();
      }
    }
    frame = requestAnimationFrame(loop);
  }

  async function startMic(id?: string) {
    mic?.close();
    mic = null;
    starting = true;
    error = '';
    try {
      mic = await openMic(id);
      deviceId = mic.deviceId;
      mics = await listMics();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      starting = false;
    }
  }

  $effect(() => {
    dialog.showModal();
    untrack(() => startMic());
    frame = requestAnimationFrame(loop);
    return () => {
      cancelAnimationFrame(frame);
      recording?.cancel();
      stopSelection?.();
      mic?.close();
      stopPlayback();
    };
  });

  function start() {
    if (!mic) return;
    stopPlayback();
    error = '';
    live = [];
    livePeak = 0;
    lastBar = 0;
    elapsed = 0;
    startedAt = performance.now();
    recording = record(mic.stream);
    step = 'recording';
  }

  async function stop() {
    const r = recording;
    if (!r) return;
    recording = null;
    try {
      const c = await decode(await r.stop());
      if (c.samples.length < c.sampleRate * MIN_SELECTION) throw new Error('The recording is too short. Try again.');
      const auto = findSoundBounds(c.samples, c.sampleRate);
      clip = c;
      bars = waveform(c.samples, BARS);
      startMs = Math.floor((1000 * auto.start) / c.sampleRate);
      endMs = Math.ceil((1000 * auto.end) / c.sampleRate);
      step = 'trim';
    } catch (e) {
      error = (e as Error).message;
      step = 'ready';
    }
  }

  function recordAgain() {
    stopSelection?.();
    clip = null;
    step = 'ready';
  }

  function toggleSelection() {
    if (stopSelection) {
      stopSelection();
      stopSelection = null;
      playingSelection = false;
      return;
    }
    if (!clip) return;
    stopPlayback();
    playingSelection = true;
    stopSelection = playClip(clip.samples, clip.sampleRate, selection.start, selection.end, () => {
      stopSelection = null;
      playingSelection = false;
    });
  }

  async function save() {
    if (!clip) return;
    stopSelection?.();
    saving = true;
    error = '';
    try {
      await onsave(clip, selection);
      dialog.close();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }

  // Keep the handles apart and redraw when the selection changes.
  function setStart(v: number) {
    startMs = Math.min(v, endMs - MIN_SELECTION * 1000);
  }
  function setEnd(v: number) {
    endMs = Math.max(v, startMs + MIN_SELECTION * 1000);
  }
  $effect(() => {
    if (step === 'trim' && canvas && totalMs) draw(bars, { from: startMs / totalMs, to: endMs / totalMs });
  });

  function draw(levels: number[], sel: { from: number; to: number } | null) {
    if (!canvas) return;
    const dpr = window.devicePixelRatio || 1;
    const w = canvas.clientWidth;
    const h = canvas.clientHeight;
    if (canvas.width !== w * dpr || canvas.height !== h * dpr) {
      canvas.width = w * dpr;
      canvas.height = h * dpr;
    }
    const g = canvas.getContext('2d')!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, w, h);
    const slot = w / BARS;
    const bw = Math.max(1, slot * 0.6);
    levels.forEach((l, i) => {
      const x = i * slot;
      const mid = (i + 0.5) / BARS;
      g.fillStyle = !sel || (mid >= sel.from && mid <= sel.to) ? '#1d6fe0' : '#c5d3e6';
      const bh = Math.max(2, l * (h - 8));
      g.fillRect(x + (slot - bw) / 2, (h - bh) / 2, bw, bh);
    });
  }

  const seconds = (ms: number) => `${(ms / 1000).toFixed(2)} s`;
</script>

<dialog class="modal record" bind:this={dialog} {onclose} aria-labelledby="record-title">
  <div class="modal-body">
    <div class="modal-head">
      <h2 id="record-title">Record “{title}”</h2>
      <p>Replaces <span class="mono">{soundName}</span> · {formatRate(sampleRate)} mono</p>
    </div>

    {#if step === 'ready'}
      <div class="original">
        <button class="play" class:playing={originalActive} aria-label="{originalActive ? 'Pause' : 'Play'} the original" onclick={() => togglePlay(originalUrl)}>
          <Icon name={originalActive ? 'pause' : 'play'} size={14} />
        </button>
        <span>Listen to the original first to match its wording and pace.</span>
      </div>

      <label class="field">
        Microphone
        <select class="input" bind:value={deviceId} onchange={(e) => startMic(e.currentTarget.value)} disabled={starting || mics.length === 0}>
          {#each mics as m, i (m.deviceId)}
            <option value={m.deviceId}>{m.label || `Microphone ${i + 1}`}</option>
          {:else}
            <option value="">{starting ? 'Asking for access…' : 'No microphone'}</option>
          {/each}
        </select>
      </label>
      <div class="meter" role="meter" aria-label="Input level" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(level * 100)}>
        <span style="width: {Math.min(100, level * 140)}%" class:hot={level > 0.95}></span>
      </div>
    {:else if step === 'recording'}
      <div class="rec-status">
        <span class="dot" aria-hidden="true"></span>
        <span class="mono timer" role="timer">{elapsed.toFixed(1)} s</span>
        <span class="limit">max. {MAX_SECONDS} s</span>
      </div>
      <canvas bind:this={canvas} class="wave" aria-label="Live waveform"></canvas>
    {:else if step === 'trim' && clip}
      <p class="hint">Drag the handles to cut off silence or mistakes. Only the blue part is kept.</p>
      <div class="trim">
        <canvas bind:this={canvas} class="wave" aria-hidden="true"></canvas>
        <div class="shade" style="left: 0; width: {(100 * startMs) / totalMs}%"></div>
        <div class="shade" style="right: 0; width: {100 - (100 * endMs) / totalMs}%"></div>
        <input
          type="range"
          aria-label="Start"
          aria-valuetext={seconds(startMs)}
          min="0"
          max={totalMs}
          step="10"
          value={startMs}
          oninput={(e) => {
            setStart(+e.currentTarget.value);
            e.currentTarget.value = String(startMs);
          }} />
        <input
          type="range"
          aria-label="End"
          aria-valuetext={seconds(endMs)}
          min="0"
          max={totalMs}
          step="10"
          value={endMs}
          oninput={(e) => {
            setEnd(+e.currentTarget.value);
            e.currentTarget.value = String(endMs);
          }} />
      </div>
      <div class="trim-info mono">
        <span>{seconds(startMs)}</span>
        <span>Keeping {seconds(endMs - startMs)} of {seconds(totalMs)}</span>
        <span>{seconds(endMs)}</span>
      </div>
    {/if}

    {#if error}<p class="form-error" role="alert">{error}</p>{/if}

    <div class="modal-actions">
      {#if step === 'ready'}
        <button type="button" class="btn" onclick={() => dialog.close()}>Cancel</button>
        <button type="button" class="btn primary rec-btn" disabled={!mic || starting} onclick={start}>
          <Icon name="mic" size={16} />Start recording
        </button>
      {:else if step === 'recording'}
        <button type="button" class="btn primary rec-btn" onclick={stop}><Icon name="stop" size={14} />Stop</button>
      {:else}
        <button type="button" class="btn" onclick={toggleSelection} disabled={saving}>
          <Icon name={playingSelection ? 'pause' : 'play'} size={14} />{playingSelection ? 'Stop' : 'Play selection'}
        </button>
        <button type="button" class="btn" onclick={recordAgain} disabled={saving}><Icon name="mic" size={16} />Record again</button>
        <span class="spacer"></span>
        <button type="button" class="btn primary" onclick={save} disabled={saving}>
          <Icon name="check" size={16} />{saving ? 'Saving…' : 'Use recording'}
        </button>
      {/if}
    </div>
  </div>
</dialog>

<style>
  dialog.record {
    width: min(560px, calc(100vw - 32px));
  }
  .original {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: 12px;
    background: var(--tint-2);
    font-size: 14px;
    color: var(--text-2);
  }
  .play {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    border: 0;
    background: var(--tint);
    color: var(--blue);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  .play:hover,
  .play.playing {
    background: var(--blue);
    color: #fff;
  }
  .meter {
    height: 8px;
    border-radius: 4px;
    background: var(--line);
    overflow: hidden;
  }
  .meter span {
    display: block;
    height: 100%;
    background: #2fa46a;
    transition: width 60ms linear;
  }
  .meter span.hot {
    background: var(--danger);
  }
  .rec-status {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .dot {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--danger);
    animation: pulse 1s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.3;
    }
  }
  .timer {
    font-size: 22px;
    font-weight: 600;
    color: var(--text);
  }
  .limit {
    font-size: 13px;
    color: var(--muted);
  }
  .wave {
    display: block;
    width: 100%;
    height: 96px;
  }
  .hint {
    font-size: 14px;
    color: var(--muted);
  }
  .trim {
    position: relative;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: #f8fafd;
    overflow: hidden;
  }
  .shade {
    position: absolute;
    top: 0;
    bottom: 0;
    background: rgba(14, 27, 44, 0.06);
    pointer-events: none;
  }
  /* Two overlaid sliders; only their handles take the pointer. */
  .trim input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    margin: 0;
    background: transparent;
    appearance: none;
    pointer-events: none;
  }
  .trim input:focus-visible {
    outline: none;
  }
  .trim input::-webkit-slider-runnable-track {
    height: 100%;
    background: transparent;
  }
  .trim input::-moz-range-track {
    background: transparent;
  }
  .trim input::-webkit-slider-thumb {
    appearance: none;
    pointer-events: auto;
    width: 14px;
    height: 96px;
    border-radius: 4px;
    background: var(--navy);
    border: 4px solid #fff;
    box-shadow: 0 0 0 1px var(--navy);
    cursor: ew-resize;
  }
  .trim input::-moz-range-thumb {
    pointer-events: auto;
    width: 6px;
    height: 88px;
    border-radius: 4px;
    background: var(--navy);
    border: 4px solid #fff;
    box-shadow: 0 0 0 1px var(--navy);
    cursor: ew-resize;
  }
  .trim input:focus-visible::-webkit-slider-thumb {
    box-shadow: 0 0 0 3px var(--blue);
  }
  .trim input:focus-visible::-moz-range-thumb {
    box-shadow: 0 0 0 3px var(--blue);
  }
  .trim-info {
    display: flex;
    justify-content: space-between;
    font-size: 12.5px;
    color: var(--muted);
  }
  .rec-btn {
    background: var(--danger) !important;
  }
  .rec-btn:hover {
    filter: brightness(0.92);
  }
  .spacer {
    flex: 1;
  }
</style>
