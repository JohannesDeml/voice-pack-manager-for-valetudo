<script lang="ts" module>
  // Inline icons (no icon font, nothing loaded from the internet). Stroke
  // icons use currentColor; `fill` marks solid ones.
  const icons = {
    play: { d: 'M8 5v14l11-7z', fill: true },
    pause: { d: 'M7 5h4v14H7zM13 5h4v14h-4z', fill: true },
    search: { d: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zm9 16-3.5-3.5' },
    upload: { d: 'M12 16V4M7 9l5-5 5 5M5 20h14' },
    folder: { d: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z' },
    check: { d: 'm5 12 5 5 9-10' },
    close: { d: 'M6 6l12 12M18 6 6 18' },
    plus: { d: 'M12 5v14M5 12h14' },
    alert: { d: 'M12 8v5m0 3.5v.5M10.3 3.9 2.6 17.5A2 2 0 0 0 4.3 20.5h15.4a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z' },
    speaker: { d: 'M11 5 6 9H3v6h3l5 4zm4.5 3.5a5 5 0 0 1 0 7m3-10a9 9 0 0 1 0 13' },
    more: { d: 'M5 10.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3zm7 0a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3zm7 0a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z', fill: true },
    mic: { d: 'M12 3a3 3 0 0 0-3 3v5a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3zM5 11a7 7 0 0 0 14 0M12 18v3' },
    undo: { d: 'M9 14 4 9l5-5M4 9h11a5 5 0 0 1 0 10h-3' },
    stop: { d: 'M7 5h10a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z', fill: true },
    pencil: { d: 'M4 20h4L19 9l-4-4L4 16z' },
    download: { d: 'M12 4v12M7 11l5 5 5-5M5 20h14' },
    copy: { d: 'M9 9h10v10H9zM5 15V5h10' },
    robot: { d: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zm0 4a5 5 0 0 0-5 5M12 7a1 1 0 1 0 0 2 1 1 0 0 0 0-2z' },
    power: { d: 'M12 3v8M7.1 6.3a7 7 0 1 0 9.8 0' },
    settings: { d: 'M4 7h10M18 7h2M4 17h4M12 17h8M16 5v4M10 15v4' },
  } as const;
  export type IconName = keyof typeof icons;
</script>

<script lang="ts">
  let { name, size = 18 }: { name: IconName; size?: number } = $props();
  const icon = $derived(icons[name]);
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  aria-hidden="true"
  fill={'fill' in icon ? 'currentColor' : 'none'}
  stroke={'fill' in icon ? 'none' : 'currentColor'}
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"><path d={icon.d} /></svg>
