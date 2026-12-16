<script>
  import { fmt, label } from './data'
  export let summary, trials
  const names = { A: 'Native Kubernetes', B: 'Threshold', C: 'KubeSentinel', N: 'Healthy control' }
  const figures = [
    '01-memory',
    '02-oom',
    '03-recovery',
    '04-utilization',
    '05-http',
    '06-exhaustion',
    '07-error',
  ]
  const titles = [
    'Memory trajectories',
    'Observed OOM events',
    'Recovery duration',
    'Memory utilization',
    'HTTP success',
    'Forecast vs. observed OOM',
    'First forecast error',
  ]
  $: native = summary?.find((r) => r.approach === 'A')
  $: control = summary?.find((r) => r.approach === 'N')
  let missing = {}
</script>

<section>
  <div class="heading">
    <h2>Comparative evaluation</h2>
    <span class="pill purple">Phase 4 archive</span>
  </div>
  {#if native}
    <p>
      Descriptive results · {native.completed} completed trials per approach. Native memory uses the last sample
      before OOM. Proactive memory uses the decision sample.
    </p>
    <div class="scroll">
      <table>
        <thead
          ><tr
            >{#each ['Approach', 'Completed', 'OOMs', 'Restarts', 'Mean memory', 'Ready', 'Verified', 'HTTP passed', 'Success'] as title}<th
                >{title}</th
              >{/each}</tr
          ></thead
        >
        <tbody
          >{#each summary.filter((r) => r.approach !== 'N') as r}<tr
              ><td class:cyan={r.approach === 'C'}>{names[r.approach]}</td><td>{r.completed}</td><td
                >{r.observed_oom}</td
              ><td>{r.restarts}</td><td>{fmt(r.mean_intervention_pct)}%</td><td
                >{fmt(r.mean_ready_s)} s</td
              ><td>{fmt(r.mean_verification_s)} s</td><td>{r.http_successes}/{r.http_requests}</td><td
                >{fmt(r.http_success_pct, 3)}%</td
              ></tr
            >{/each}</tbody
        >
      </table>
    </div>
  {:else}<p>Research summary unavailable</p>{/if}
</section>
<div class="two">
  <section>
    <h2>Native prediction accuracy</h2>
    {#if native}<p>First valid forecast per completed native trial</p>
      {#each [['Mean advance warning', native.mean_lead_s], ['Mean absolute error', native.mae_s], ['Median absolute error', native.median_absolute_error_s]] as row}<div
          class="row"
        >
          {row[0]}<b>{fmt(row[1])} s</b>
        </div>{/each}{/if}
  </section>
  <section>
    <h2>Healthy negative control</h2>
    {#if control}<p>Active predictive policy without memory growth</p>
      <div class="row">Unnecessary actions<b>{control.unnecessary_actions}</b></div>
      <div class="row">OOMs / restarts<b>{control.observed_oom} / {control.restarts}</b></div>
      <div class="row">HTTP passed<b>{control.http_successes}/{control.http_requests}</b></div>{/if}
  </section>
</div>
<section>
  <details>
    <summary>Trial ledger · {trials?.length ?? 'Unavailable'} attempts</summary>
    {#if trials}<div class="scroll">
        <table>
          <thead
            ><tr
              ><th>Trial ID</th><th>Approach</th><th>Outcome</th><th>Memory</th><th>Ready (s)</th><th
                >Verified (s)</th
              ><th>Lead (s)</th><th>Error (s)</th><th>HTTP</th></tr
            ></thead
          >
          <tbody
            >{#each trials as t}<tr
                ><td>{t.trial_id}</td><td>{names[t.approach]}</td><td
                  title={t.reason}
                  class:amber={t.outcome !== 'completed'}>{label(t.outcome)}</td
                ><td>{t.intervention_pct ? fmt(t.intervention_pct) + '%' : '—'}</td><td
                  >{fmt(t.ready_s)}</td
                ><td>{fmt(t.verification_s)}</td><td>{fmt(t.lead_s)}</td><td>{fmt(t.signed_error_s)}</td
                ><td>{t.successful}/{t.requests}</td></tr
              >{/each}</tbody
          >
        </table>
      </div>{/if}
  </details>
</section>
<h2>Research figures</h2>
<div class="two">
  {#each figures as name, i}
    {@const url = '/figures/' + name + '.png'}
    <a class="figure" href={url} target="_blank" rel="noreferrer"
      >{#if !missing[name]}<img
          src={url}
          alt={titles[i]}
          on:error={() => (missing[name] = true)}
        />{:else}{titles[i]} unavailable{/if}</a
    >
  {/each}
</div>
