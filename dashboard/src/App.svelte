<script>
  import { onMount } from 'svelte'
  import {
    pages,
    routes,
    pageIndex,
    current,
    clock,
    fmt,
    label,
    colors,
    mib,
    get,
    projection,
    controllerSeries,
    duration,
  } from './data'
  import Icon from './Icon.svelte'
  import Chart from './Chart.svelte'
  import History from './History.svelte'
  import Research from './Research.svelte'
  const icons = ['grid', 'pulse', 'forecast', 'shield', 'history', 'science']
  const descriptions = [
    'Dashboard observer · Live cluster health and memory telemetry',
    'Inspect container identity, resource use and readiness',
    'Dashboard observer · Ruptura memory exhaustion forecasts',
    'Policy settings and controller decisions',
    'Session decisions and recorded recovery evidence',
    'Recorded measurements from the controlled evaluation',
  ]
  let page = pageIndex(location.hash),
    open = false,
    now = Date.now(),
    data = null,
    network = 'Connecting',
    busy = false
  let selected = '',
    archive,
    summary,
    trials,
    timer,
    mounted = true,
    detections = {}
  $: connected = network === 'Connected'
  $: lab = connected ? data.lab : null
  $: fresh = connected && current(data, now)
  $: pods = fresh
    ? data.workloads.map((p, i) => ({
        ...p,
        color: colors[i % colors.length],
        ready: lab.inventory?.find((item) => item.container_id === p.container_id)?.ready,
      }))
    : []
  $: predictions = fresh ? data.predictions : []
  $: pod = pods.find((p) => p.container_id === selected) || pods[0]
  $: warming = pods.some((p) => p.status === 'warming_up')
  $: policy = data?.policy
  $: demo = data?.demo
  $: liveDemo = connected && demo?.live && now-Date.parse(demo.heartbeat)<12000
  $: cliForecast = liveDemo && fresh && demo.forecast && now-Date.parse(demo.forecast.observed_at)<=30000 ? demo.forecast : null
  $: shop = data?.namespace === 'kubesentinel-demo'
  $: order = lab?.order
  $: totals = order?.metrics && now-Date.parse(order.metrics.observed_at)<=30000 ? order.metrics : null
  $: decision = demo?.decisions?.at(-1)
  $: eligible = cliForecast && decision?.event==='would_recover'
    && projection(cliForecast)>now && projection(cliForecast)-now<=1000*policy.window_s
    && cliForecast.confidence>=policy.agreement
  $: demoLabel = (shop ? 'Phase 6B' : 'Phase 6') + (liveDemo ? ' · Scoped CLI' : ' · Recorded CLI')
  $: controllerPlot = controllerSeries(pods,cliForecast)
  $: activity = [...(data?.activity || []), ...(data?.session || [])]
    .sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp))
    .slice(0, 5)
  $: mode = connected ? label(data.mode) : '—'
  $: tiles = [
    [
      'cluster',
      'Ready nodes',
      lab?.nodes != null ? lab.ready_nodes + ' / ' + lab.nodes : '—',
      lab?.kubernetes ? 'Kubernetes connected' : 'Cluster unavailable',
      '#53b6ff',
    ],
    [
      'box',
      shop ? 'Inventory replicas' : 'Ready replicas',
      lab?.desired ? lab.ready + ' / ' + lab.desired : '—',
      lab?.desired ? (shop ? 'Forecasting Inventory' : '1 monitored deployment') : 'Inventory unavailable',
      '#38dcbc',
    ],
    [
      'forecast',
      'Active predictions',
      fresh ? predictions.length : '—',
      fresh
        ? warming
          ? 'Collecting observations'
          : predictions.length
            ? 'Forecast detected'
            : 'No current predictions'
        : 'Awaiting telemetry',
      '#b098ff',
    ],
    [
      'eye',
      'Operating mode',
      mode,
      connected
        ? data.recovery_enabled
          ? 'Recovery enabled'
          : 'Dashboard recovery disabled'
        : 'Status unavailable',
      '#f6bc65',
    ],
  ]
  async function poll() {
    if (busy) return
    clearTimeout(timer)
    busy = true
    try {
      data = await get('overview')
      network = 'Connected'
      now = Date.now()
    } catch {
      network = 'Disconnected'
    } finally {
      busy = false
      if (mounted) timer = setTimeout(poll, 4000)
    }
  }
  async function archives() {
    const [a, b, c] = await Promise.allSettled([
      get('recoveries'),
      get('research/summary'),
      get('research/trials'),
    ])
    if (a.value) {
      archive = a.value.phase3
      detections = a.value.phase3_detections || {}
    }
    if (b.value) summary = b.value
    if (c.value) trials = c.value
  }
  onMount(() => {
    poll()
    archives()
    const tick = setInterval(() => (now = Date.now()), 1000)
    const retry = setInterval(() => {
      if (!archive || !summary || !trials) archives()
    }, 30000)
    return () => {
      mounted = false
      clearInterval(tick)
      clearInterval(retry)
      clearTimeout(timer)
    }
  })
  function navigate() {
    page = pageIndex(location.hash)
    open = false
    window.scrollTo(0, 0)
  }
</script>

<svelte:window
  on:hashchange={navigate}
  on:keydown={(e) => {
    if (e.key === 'Escape') open = false
  }}
/>
{#if open}<button class="scrim" aria-label="Close navigation" on:click={() => (open = false)}
  ></button>{/if}
<aside class:open>
  <div class="brand"><Icon name="logo" size={34} /><strong>Kube<span>Sentinel</span></strong></div>
  <nav>
    {#each pages as title, i}
      {#if [0, 3, 5].includes(i)}<div class="group">
          {i === 0 ? 'Observability' : i === 3 ? 'Recovery' : 'Evaluation'}
        </div>{/if}
      <a
        href={'#' + routes[i]}
        class:active={i === page}
        aria-current={i === page ? 'page' : undefined}
        on:click={() => (open = false)}><Icon name={icons[i]} />{title}</a
      >
    {/each}
  </nav>
  <div class="asidefoot">
    <div><Icon name="lock" size={16} />Read-only dashboard</div>
    <small>Local runtime · {mode}</small>
  </div>
</aside>
<main>
  <header>
    <button class="menu" aria-label="Open navigation" on:click={() => (open = true)}
      ><Icon name="menu" /></button
    >
    <div class="scope">
      <Icon name="cluster" />{data?.cluster ?? 'Cluster'}<span>/</span><Icon
        name="layers"
        size={16}
      />{data?.namespace ?? 'Namespace'}
    </div>
    <div class="tools">
      <span class="signal" class:green={connected} class:red={network === 'Disconnected'}
        ><i></i> API {network}</span
      ><button title="Refresh snapshot" aria-label="Refresh snapshot" disabled={busy} on:click={poll}
        ><Icon name="refresh" size={16} /></button
      >
    </div>
  </header>
  <div class="wrap">
    <div class="title">
      <div>
        <h1>{pages[page]}</h1>
        <p>{descriptions[page]}</p>
      </div>
      {#if page < 4}<div class="updated">
          <Icon name="clock" size={15} />Latest sample <b>{fresh ? clock(data.latest) : '—'}</b>
        </div>{/if}
    </div>
    {#if page < 5 && !fresh}<div class="notice">
        {network === 'Connecting'
          ? 'Connecting to the local runtime…'
          : !connected
            ? 'API disconnected · Reconnecting automatically. Live values hidden.'
            : !lab.kubernetes
              ? 'Kubernetes unavailable'
              : !lab.prometheus
                ? 'Prometheus data unavailable'
                : data.telemetry === 'invalid_data'
                  ? 'Invalid telemetry · Waiting for validated samples.'
                  : 'Stale telemetry · Waiting for fresh samples.'}{#if data?.last_success}
          Last collection {clock(data.last_success)}.{/if}
      </div>{/if}
    {#if shop && page < 4}
      <section class="shop">
        <div class="heading">
          <h2>Live shop · Order → Inventory</h2>
          <span class="pill" class:purple={!eligible}>{eligible ? 'Inventory · Dry-run passed' : 'No eligible Inventory pod'}</span>
        </div>
        <div class="two">
          <div>
            <div class="row">Order Service<b>{order ? (order.ready ? 'Ready' : 'Not ready') : 'Unknown'}</b></div>
            <div class="row">Accepted / failed<b>{totals ? totals.success+' / '+totals.failed : '—'}</b></div>
            <small>Current Order process · {totals ? mib(totals.usage_bytes)+' / '+mib(totals.limit_bytes)+' MiB' : 'Metrics unavailable'} · Observe only</small>
            {#if page===1 && order}<p class="mono">{order.pod} · {order.pod_uid}</p><small>{order.container_id}</small>{/if}
          </div>
          <div>
            <div class="row">Inventory Service<b>{lab?.desired ? lab.ready+' / '+lab.desired+' ready' : 'Unknown'}</b></div>
            {#each lab?.inventory || [] as item}
              {@const sample=pods.find(p=>p.container_id===item.container_id)}
              <div class="row">{item.pod}<b>{item.ready ? (sample ? fmt(sample.utilization_pct,1)+'%' : 'Ready') : 'Not ready'}</b></div>
            {/each}
          </div>
        </div>
        <p>Only Inventory is opted in. Research Results shows the frozen Phase 4 trials.</p>
      </section>
    {/if}
    {#if demo && ((liveDemo && page < 4) || page === 3 || page === 4)}
      <section>
        <div class="heading"><h2>{demoLabel}</h2>
          <span class="pill" class:purple={!liveDemo}>{liveDemo ? (demo.armed?'UID authorized':'Gate closed') : (demo.outcome==='running'?'Feed disconnected':label(demo.outcome))}</span>
        </div>
        <p>{demo.pod} · Last update {new Date(demo.heartbeat).toLocaleString()} · Run {demo.run.slice(0,8)}</p>
        {#if cliForecast}
          <div class="row">Controller forecast at {clock(cliForecast.observed_at)}<b>{duration(cliForecast.eta_seconds)} ETA · {fmt(cliForecast.confidence*100,2)}% agreement · {fmt(cliForecast.utilization_pct,1)}% memory</b></div>
          {#if page===2 && controllerPlot.length}
            <div class="row">{label(cliForecast.failure_type)} · {label(cliForecast.severity)}<b>Remaining {duration((projection(cliForecast)-now)/1000)}</b></div>
            <div class="row">Early / late at sample<b>{duration(cliForecast.early_seconds)} / {duration(cliForecast.late_seconds)}</b></div>
            <Chart pods={controllerPlot} forecast/>
            <p>Observed target samples through the CLI scrape. The dashed guide uses the scoped controller's ETA. Only that controller evaluates this run for recovery.</p>
          {/if}
        {:else if liveDemo}
          <p>No fresh CLI forecast for the original container.</p>
        {/if}
        {#if page===3 || page===4}
          {#if demo.decisions?.length}
            <History events={demo.decisions} source={demoLabel}/>
          {:else}<p>No scoped controller decisions recorded.</p>{/if}
        {/if}
      </section>
    {/if}
    {#if page === 0}
      <div class="tiles">
        {#each tiles as t}
          <section class="tile" style:--accent={t[4]}>
            <div class="tiletop"><span>{t[1]}</span><em><Icon name={t[0]} size={19} /></em></div>
            <strong>{t[2]}</strong><small>{t[3]}</small>
          </section>
        {/each}
      </div>
      <div class="wide">
        <section><Chart {pods} /></section>
        <section>
          <div class="heading">
            <h2>Pod status</h2>
            <a class="link" href="#monitoring">View all <Icon name="arrow" size={15} /></a>
          </div>
          {#each pods as p}
            <a class="pod" href="#monitoring" on:click={() => (selected = p.container_id)}
              ><div>
                <span style:color={p.color}><Icon name="box" /></span><b>{p.pod}</b><span
                  class="dot"
                  class:green={p.ready}
                  class:amber={!p.ready}><i></i>{p.ready ? 'Ready' : 'Not ready'}</span
                >
              </div>
              <div class="bar">
                <div style:width={p.utilization_pct + '%'} style:background={p.color}></div>
              </div>
              <div>
                <small>{mib(p.usage_bytes)} / {p.limit_bytes / 1048576} MiB</small><b
                  >{fmt(p.utilization_pct, 1)}%</b
                >
              </div></a
            >
          {:else}<p>Waiting for live measurements</p>{/each}
          <div class="row">Deployment<b>{data?.deployment ?? '—'}</b></div>
        </section>
        <section>
          <div class="heading">
            <h2>Recent activity</h2>
            <small>Dashboard session</small>
          </div>
          {#each activity as a}<div class="event">
              <em><Icon name={a.event ? 'shield' : 'pulse'} size={16} /></em>
              <div>
                <b
                  >{a.status === 'warming_up'
                    ? 'Collecting observations'
                    : a.status === 'healthy'
                      ? 'No qualifying forecast'
                      : label(a.event || a.status)}</b
                ><small>{a.pod || a.prediction.pod} {a.reason ? '· ' + label(a.reason) : ''}</small>
              </div>
              <small>{clock(a.timestamp)}</small>
            </div>
          {:else}<p>No events recorded</p>{/each}
        </section>
        <section>
          <h2>Runtime health</h2>
          {#each [['Kubernetes API', lab?.kubernetes], ['Prometheus', lab?.prometheus], ['Telemetry', fresh]] as item}
            <div class="row">
              {item[0]}<span class:green={item[1]} class:amber={!item[1]} class="dot"
                ><i></i>{item[1]
                  ? item[0] === 'Telemetry'
                    ? 'Fresh'
                    : 'Connected'
                  : 'Unavailable'}</span
              >
            </div>{/each}
          <div class="row">
            Runtime uptime<b
              >{connected ? Math.floor(data.uptime_s / 60) + 'm ' + (data.uptime_s % 60) + 's' : '—'}</b
            >
          </div>
        </section>
      </div>
    {:else if page === 1}
      <section>
        <h2>{shop ? 'Inventory replicas' : 'Experimental replicas'}</h2>
        <div class="scroll">
          <table>
            <thead
              ><tr
                ><th>Pod</th><th>Readiness</th><th>Memory</th><th>Utilization</th><th>CPU</th><th
                  >Restarts</th
                ><th>Observed</th></tr
              ></thead
            >
            <tbody
              >{#each lab?.inventory || [] as item}
                {@const p = pods.find((p) => p.container_id === item.container_id)}
                <tr class:chosen={p && p === pod}
                  ><td
                    ><button disabled={!p} on:click={() => (selected = p.container_id)}
                      >{item.pod}</button
                    ></td
                  ><td class:green={item.ready}>{item.ready ? 'Ready' : 'Not ready'}</td><td
                    >{p ? mib(p.usage_bytes) + ' / ' + p.limit_bytes / 1048576 + ' MiB' : '—'}</td
                  ><td
                    >{#if p}{fmt(p.utilization_pct, 1)}%
                      <div class="bar">
                        <div style:background={p.color} style:width={p.utilization_pct + '%'}></div>
                      </div>{:else}—{/if}</td
                  ><td>{p && item.cpu_millicores != null ? fmt(item.cpu_millicores, 3) + ' m' : '—'}</td
                  ><td>{item.restarts}</td><td>{clock(p?.observed_at)}</td></tr
                >
              {/each}</tbody
            >
          </table>
        </div>
      </section>
      {#if pod}<div class="wide">
          <section><Chart pods={[pod]} /></section>
          <section>
            <h2>Container identity</h2>
            {#each [['Namespace', pod.namespace], ['Deployment', pod.deployment], ['Container', pod.container], ['Pod UID', pod.pod_uid], ['Container ID', pod.container_id]] as pair}<div
                class="identity"
              >
                <small>{pair[0]}</small><code>{pair[1]}</code>
              </div>{/each}
          </section>
        </div>{/if}
    {:else if page === 2}
      <h2>Dashboard observer · Independent history</h2>
      {#if fresh && !predictions.length}<div class="notice calm">
          <Icon name="pulse" />
          {warming
            ? 'Collecting observations · The estimator needs at least five distinct samples spanning ten minutes.'
            : 'No qualifying trend in the dashboard observer window.'}
        </div>{/if}
      <div class="two">
        {#each pods as p}
          <section>
            <div class="heading">
              <h3>{p.pod}</h3>
              <span class="pill" class:red={p.severity === 'critical'}
                >{p.status==='healthy'?'No forecast':label(p.severity || p.status)}</span
              >
            </div>
            <p>{p.container} · {clock(p.observed_at)} · {fmt(p.utilization_pct)}% memory</p>
            {#if projection(p)}
              <h2>{label(p.failure_type)}</h2>
              {#if p.severity==='info'}<p>Informational trend extrapolation. This does not confirm an imminent failure or recovery eligibility.</p>{/if}
              <div class="row">
                Remaining ETA<b>{duration((projection(p) - now) / 1000)}</b>
              </div>
              <div class="row">
                Early ETA at sample<b>{duration(p.early_seconds)}</b>
              </div>
              <div class="row">Late ETA at sample<b>{duration(p.late_seconds)}</b></div>
              <div class="row">Trend agreement<b>{fmt(p.confidence * 100, 1)}%</b></div>
            {:else}<div class="row">
                Observation span<b
                  >{Math.floor((Date.parse(p.observed_at) - Date.parse(p.points[0].at)) / 1000)} s</b
                >
              </div>
              <div class="row">
                Forecast<b
                  >{p.status === 'warming_up' ? 'Collecting observations' : 'No qualifying trend'}</b
                >
              </div>{/if}
          </section>{/each}
      </div>
      <section>
        <Chart {pods} forecast />
        <p>
          Solid lines show observations. A dashed guide connects a valid forecast to the memory limit at
          its estimated exhaustion time. Trend agreement is not a calibrated probability.
        </p>
      </section>
    {:else if page === 3}
      <div class="two">
        <section>
          <h2>Recovery policy</h2>
          {#if policy}{#each [['ETA threshold', policy.window_s + ' s'], ['Minimum trend agreement', fmt(policy.agreement * 100, 0) + '%'], ['Consecutive predictions', policy.consecutive], ['Maximum sample age', policy.fresh_s + ' s'], ['Minimum healthy peers', policy.min_peers], ['Cooldown', policy.cooldown_s + ' s'], ['Verification timeout', policy.timeout_s + ' s']] as pair}
              <div class="row">{pair[0]}<b>{pair[1]}</b></div>{/each}{/if}
        </section>
        <section>
          <h2>Dashboard safety controls</h2>
          <div class="row">Operating mode<b>{mode}</b></div>
          <div class="row">
            Active recovery<b
              >{connected ? (data.recovery_enabled ? 'Enabled' : 'Disabled') : 'Unknown'}</b
            >
          </div>
          <div class="row">Authorization<b>{connected ? 'No eviction capability' : 'Unknown'}</b></div>
          <div class="row">
            Phase 4 STOP file<b
              >{!connected || data.phase4_stop == null
                ? 'Unknown'
                : data.phase4_stop
                  ? 'Present'
                  : 'Absent'}</b
            >
          </div>
          <p>
            The STOP file belongs to the experiment runner. This dashboard cannot authorize evictions or
            start growth.
          </p>
        </section>
      </div>
      <section>
        <div class="heading">
          <h2>Dashboard timeline</h2>
          <a class="link" href="#history">View history <Icon name="arrow" size={15} /></a>
        </div>
        <History events={data?.session || []} />{#if data?.mode === 'observe'}<p>
            Observe mode records forecasts only. Dry-run mode evaluates eligibility and safety checks.
          </p>{/if}
      </section>
    {:else if page === 4}
      <section>
        <h2>Dashboard session</h2>
        <History events={data?.session || []} />
      </section>
      <section>
        {#if archive}<History events={archive} archive {detections} />{:else}<p>
            Phase 3 recovery log unavailable
          </p>{/if}
      </section>
    {:else}<Research {summary} {trials} />{/if}
  </div>
</main>
