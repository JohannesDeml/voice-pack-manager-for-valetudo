<script lang="ts">
  import { untrack } from 'svelte';
  // Installs a pack on the robot: sets up the robot if needed, then shows
  // the install's progress. Closing the dialog doesn't stop the install.
  import Icon from './Icon.svelte';
  import RobotForm from './RobotForm.svelte';
  import { api, ApiError, type InstallPhase, type PackSummary, type RobotStatus } from '../lib/api';
  import { active, robot, startInstall } from '../lib/robot.svelte';
  import { toast, toastError } from '../lib/state.svelte';

  let { pack, onclose }: { pack: PackSummary; onclose: () => void } = $props();

  let dialog: HTMLDialogElement;
  let status = $state<RobotStatus | null>(null);
  let view = $state<'checking' | 'setup' | 'ready' | 'progress'>('checking');
  let checkError = $state('');
  let checkHint = $state('');
  let starting = $state(false);
  let locating = $state(false);

  // The job shown: the one for this pack, or one still running for another.
  const job = $derived(
    robot.job && (active(robot.job) || (robot.job.pack.kind === pack.kind && robot.job.pack.slug === pack.slug && view === 'progress'))
      ? robot.job
      : null,
  );
  const otherRunning = $derived(!!job && active(job) && (job.pack.kind !== pack.kind || job.pack.slug !== pack.slug));

  // Runs once when the dialog opens; untracked so that saving settings or a
  // new job doesn't run it again.
  $effect(() => {
    dialog.showModal();
    untrack(() => {
      if (robot.job && active(robot.job)) view = 'progress';
      else check();
    });
  });

  // Another pack's install, shown while it ran, has ended: carry on with
  // this pack.
  $effect(() => {
    if (view === 'progress' && !job) untrack(check);
  });

  async function check() {
    if (!robot.settings) {
      try {
        robot.settings = await api.robot();
      } catch {
        // shown by the check below
      }
    }
    if (!robot.settings?.address) {
      view = 'setup';
      return;
    }
    view = 'checking';
    checkError = checkHint = '';
    try {
      status = await api.checkRobot();
      robot.name = status.name;
      view = 'ready';
    } catch (e) {
      checkError = (e as Error).message;
      checkHint = e instanceof ApiError ? e.hint : '';
      view = 'setup';
    }
  }

  function connected(s: RobotStatus) {
    status = s;
    checkError = checkHint = '';
    view = 'ready';
  }

  async function install() {
    starting = true;
    try {
      await startInstall(pack);
      view = 'progress';
    } catch (e) {
      toastError(e);
    } finally {
      starting = false;
    }
  }

  async function locate() {
    locating = true;
    try {
      await api.locateRobot();
    } catch (e) {
      toastError(e);
    } finally {
      locating = false;
    }
  }

  function close() {
    if (job && active(job)) toast('The install continues in the background.');
    dialog.close();
  }

  const STEPS: { phases: InstallPhase[]; label: string }[] = [
    { phases: ['preparing'], label: 'Pack the sounds' },
    { phases: ['connecting'], label: 'Ask the robot to install the pack' },
    { phases: ['waiting', 'downloading'], label: 'Robot downloads the pack from this computer' },
    { phases: ['installing'], label: 'Robot installs the pack' },
  ];
  const ORDER: InstallPhase[] = ['preparing', 'connecting', 'waiting', 'downloading', 'installing', 'done'];

  /** How far a step is, given the job's phase (for a failed job, the
   *  phase it stopped in). */
  function stepState(step: (typeof STEPS)[number], at: InstallPhase, failed: boolean) {
    const idx = ORDER.indexOf(at);
    if (idx > ORDER.indexOf(step.phases[step.phases.length - 1])) return 'done';
    if (idx >= ORDER.indexOf(step.phases[0])) return failed ? 'failed' : 'current';
    return 'todo';
  }

  const percent = (p: number) => (p >= 0 ? ` ${Math.round(p * 100)} %` : '');
</script>

<dialog class="modal install" bind:this={dialog} {onclose} aria-labelledby="install-title">
  <div class="modal-body">
    <div class="modal-head">
      <h2 id="install-title">Install “{job?.packName ?? pack.name}” on your robot</h2>
      {#if view === 'setup'}
        <p>The app sends the pack to your robot through Valetudo. Where can it reach the robot?</p>
      {/if}
    </div>

    {#if view === 'checking'}
      <p class="loading"><span class="spinner" aria-hidden="true"></span>Connecting to the robot…</p>
      <div class="modal-actions"><button class="btn" onclick={close}>Cancel</button></div>
    {:else if view === 'setup'}
      {#if checkError}
        <div class="problem" role="alert">
          <Icon name="alert" />
          <span><strong>{checkError}</strong>{#if checkHint}<br />{checkHint}{/if}</span>
        </div>
      {/if}
      <RobotForm submitLabel="Connect" onconnected={connected} oncancel={close} />
    {:else if view === 'ready' && status}
      <div class="robot-card">
        <span class="robot-icon"><Icon name="robot" size={22} /></span>
        <span class="robot-text">
          <strong>{status.name}</strong>
          <span>{status.address.replace(/^https?:\/\//, '')}{status.valetudoVersion ? ` · Valetudo ${status.valetudoVersion}` : ''}</span>
        </span>
        <button class="btn small" onclick={() => (view = 'setup')}>Change</button>
      </div>
      {#if !status.voicePacks}
        <div class="problem" role="alert">
          <Icon name="alert" />
          <span><strong>This robot can't install voice packs through Valetudo.</strong><br />Valetudo offers voice packs only for some robots, for example most Roborock models.</span>
        </div>
        <div class="modal-actions"><button class="btn" onclick={close}>Close</button></div>
      {:else}
        <ul class="notes">
          <li>The robot downloads the pack from this computer, so keep the app open until it is done (about a minute).</li>
          <li>If your computer asks whether Voice Pack Manager may accept incoming connections, allow it.</li>
          <li>The pack replaces the robot's current voice. To go back, install the official pack again.</li>
        </ul>
        <div class="modal-actions">
          <button class="btn" onclick={close}>Cancel</button>
          <button class="btn primary" disabled={starting} onclick={install}>
            {#if starting}<span class="spinner" aria-hidden="true"></span>Starting…{:else}Install on robot{/if}
          </button>
        </div>
      {/if}
    {:else if view === 'progress' && job}
      {#if otherRunning}
        <p class="note">Another pack, “{job.packName}”, is being installed right now. Wait until it is done.</p>
      {/if}
      <ol class="steps">
        {#each STEPS as step (step.label)}
          {@const failed = job.phase === 'failed'}
          {@const st = stepState(step, failed ? (job.failedIn ?? 'preparing') : job.phase, failed)}
          <li class={st}>
            <span class="dot" aria-hidden="true">
              {#if st === 'done'}<Icon name="check" size={14} />{:else if st === 'current'}<span class="spinner"></span>{:else if st === 'failed'}<Icon name="close" size={14} />{/if}
            </span>
            <span>
              {step.label}{#if st === 'current' && step.phases.includes(job.phase)}<span class="pct">{percent(job.progress)}</span>{/if}
              {#if st === 'current' && job.phase === 'waiting'}<span class="sub">Waiting for the robot…</span>{/if}
            </span>
            <span class="visually-hidden">{st === 'done' ? 'done' : st === 'current' ? 'in progress' : st === 'failed' ? 'failed' : 'to do'}</span>
          </li>
        {/each}
      </ol>

      {#if job.phase === 'done'}
        <div class="success" role="status">
          <Icon name="check" />
          <span><strong>Installed on {job.robot}.</strong> Your robot speaks with the new voice now.</span>
        </div>
        <div class="modal-actions">
          {#if status?.canLocate ?? true}
            <button class="btn" disabled={locating} onclick={locate}><Icon name="speaker" size={16} />Let the robot speak</button>
          {/if}
          <button class="btn primary" onclick={() => dialog.close()}>Done</button>
        </div>
      {:else if job.phase === 'failed'}
        <div class="problem" role="alert">
          <Icon name="alert" />
          <span><strong>{job.error}</strong>{#if job.hint}<br />{job.hint}{/if}</span>
        </div>
        {#if job.valetudoLog?.length}
          <details class="vlog">
            <summary>What Valetudo logged</summary>
            <pre>{job.valetudoLog.join('\n')}</pre>
          </details>
        {/if}
        <div class="modal-actions">
          <button class="btn" onclick={() => (view = 'setup')}>Robot settings</button>
          <button class="btn primary" disabled={starting} onclick={install}>Try again</button>
        </div>
      {:else}
        <div class="modal-actions">
          <button class="btn" onclick={close}>Hide</button>
        </div>
      {/if}
    {/if}
  </div>
</dialog>

<style>
  .vlog {
    font-size: 13px;
    color: var(--muted);
  }
  .vlog summary {
    cursor: pointer;
  }
  .vlog pre {
    max-height: 220px;
    margin-top: 8px;
    padding: 10px 12px;
    overflow: auto;
    border-radius: 8px;
    background: var(--ground);
    color: var(--text-2);
    font-family: var(--mono);
    font-size: 11.5px;
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  dialog.install {
    width: min(520px, calc(100vw - 32px));
  }
  .loading {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 16px 0;
    color: var(--muted);
    font-size: 14px;
  }
  .robot-card {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px;
    border: 1px solid var(--border);
    border-radius: 14px;
  }
  .robot-icon {
    width: 44px;
    height: 44px;
    flex: none;
    border-radius: 12px;
    background: var(--tint);
    color: var(--blue);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .robot-text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 13px;
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .robot-text strong {
    font-size: 15px;
    color: var(--text);
  }
  .btn.small {
    height: 36px;
    padding: 0 12px;
  }
  .notes {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 14px;
    line-height: 1.5;
    color: var(--text-2);
  }
  .note {
    font-size: 14px;
    color: var(--text-2);
  }
  .steps {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .steps li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    font-size: 14px;
    color: var(--muted);
  }
  .steps li.current,
  .steps li.done {
    color: var(--text);
  }
  .steps li.current {
    font-weight: 600;
  }
  .steps li.failed {
    color: var(--danger);
    font-weight: 600;
  }
  .dot {
    width: 24px;
    height: 24px;
    flex: none;
    border-radius: 50%;
    border: 2px solid var(--border-2);
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .done .dot {
    background: var(--blue);
    border-color: var(--blue);
    color: #fff;
  }
  .current .dot {
    border-color: var(--blue);
    color: var(--blue);
  }
  .failed .dot {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
  .pct {
    font-variant-numeric: tabular-nums;
    color: var(--blue-dark);
  }
  .sub {
    display: block;
    font-weight: 400;
    font-size: 13px;
    color: var(--muted);
  }
  .problem,
  .success {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 12px 14px;
    border-radius: 12px;
    font-size: 14px;
    line-height: 1.5;
  }
  .problem {
    background: #fdecea;
    color: var(--danger);
  }
  .success {
    background: #e6f6ee;
    color: #11643f;
  }
</style>
