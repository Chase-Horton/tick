<script lang="ts">
  let { size = 22 }: { size?: number } = $props();
</script>

<!-- tk's mark: a check inside a rounded square, warm to cool like the rich palette. -->
<svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
  <defs>
    <linearGradient id="tkg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#fab387" />
      <stop offset="0.55" stop-color="#f38ba8" />
      <stop offset="1" stop-color="#cba6f7" />
    </linearGradient>
  </defs>
  <rect x="1" y="1" width="30" height="30" rx="9" fill="url(#tkg)" />
  <path d="M9.5 16.5l4.2 4.2 8.8-9.4" fill="none" stroke="#fff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round" />
</svg>
