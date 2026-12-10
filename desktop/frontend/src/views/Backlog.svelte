<script lang="ts">
  import { app } from '../lib/app.svelte';
  import Toolbar from '../components/Toolbar.svelte';
  import BacklogList from '../components/BacklogList.svelte';
  let all = $state(true);
</script>

<Toolbar title="Backlog">
  <button class="btn" class:on={!all} onclick={() => (all = !all)}>Hide blocked and waiting</button>
</Toolbar>
<div class="scroll">
  <div class="page">
    <p class="dim lead">Open tasks with no day. Drag one onto a day in the Board, the Timeline day, or a project. Press <kbd>Shift+S</kbd> to plan the selected task for today.</p>
    {#key all}<BacklogList {all} publish />{/key}
  </div>
</div>
<span hidden>{app.view}</span>

<style>
  .scroll {
    flex: 1;
    overflow: auto;
  }
  .page {
    max-width: 760px;
    margin: 0 auto;
    padding: 8px 32px 60px;
  }
  .lead {
    font-size: 13px;
    margin: 4px 0 16px;
  }
  kbd {
    font: 11px var(--mono);
    padding: 1px 5px;
    border-radius: 4px;
    background: var(--s3);
  }
</style>
