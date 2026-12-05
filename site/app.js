// Tabs: arrow keys move between tabs; without script every panel shows.
document.querySelectorAll('[data-switch]').forEach((root) => {
  const tabs = [...root.querySelectorAll('[role="tab"]')];
  const select = (tab, focus) => {
    tabs.forEach((t) => {
      const on = t === tab;
      t.setAttribute('aria-selected', String(on));
      t.tabIndex = on ? 0 : -1;
      document.getElementById(t.getAttribute('aria-controls')).hidden = !on;
    });
    if (focus) tab.focus();
  };
  tabs.forEach((tab, i) => {
    tab.addEventListener('click', () => select(tab, false));
    tab.addEventListener('keydown', (e) => {
      const next = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
      if (next === undefined) return;
      e.preventDefault();
      select(tabs[(next + tabs.length) % tabs.length], true);
    });
  });
  select(tabs.find((t) => t.getAttribute('aria-selected') === 'true') || tabs[0], false);
});

// Copy buttons on every code block.
document.querySelectorAll('.code').forEach((block) => {
  const code = block.querySelector('code');
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'copy';
  btn.textContent = 'Copy';
  const name = block.dataset.name || 'command';
  btn.setAttribute('aria-label', `Copy ${name}`);
  const live = document.createElement('span');
  live.className = 'visually-hidden';
  live.setAttribute('role', 'status');
  block.append(btn, live);
  btn.addEventListener('click', async () => {
    const text = [...code.childNodes]
      .filter((n) => !(n.nodeType === 1 && n.classList.contains('c')))
      .map((n) => n.textContent).join('').trim();
    try {
      await navigator.clipboard.writeText(text);
      btn.textContent = 'Copied';
      live.textContent = `Copied ${name} to the clipboard`;
    } catch {
      getSelection().selectAllChildren(code);
      btn.textContent = 'Selected';
      live.textContent = 'Copy failed. The text is selected. Press Ctrl+C or Command+C.';
    }
    setTimeout(() => { btn.textContent = 'Copy'; live.textContent = ''; }, 2000);
  });
});

// Retention ruler: the same grammar as internal/gos3/duration.go.
const GO_UNITS = { ns: 1e-6, us: 1e-3, 'µs': 1e-3, 'μs': 1e-3, ms: 1, s: 1e3, m: 6e4, h: 3.6e6 };
const GO_DURATION = /^(?:(?:\d+\.?\d*|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+$/;
const TOKEN = /(\d+)([a-zA-Zµμ]+)/g;

function cutoff(now, expr) {
  const s = expr.trim();
  if (!s) throw new Error('Type a duration, for example 7d.');
  if (s.startsWith('-')) throw new Error('The duration must be positive.');
  if (GO_DURATION.test(s)) {
    let ms = 0;
    for (const [, n, u] of s.matchAll(/(\d+\.?\d*|\.\d+)(ns|us|µs|μs|ms|s|m|h)/g)) ms += parseFloat(n) * GO_UNITS[u];
    if (ms <= 0) throw new Error('The duration must be positive.');
    const c = new Date(now.getTime() - ms);
    if (Number.isNaN(c.getTime()) || c.getFullYear() < 1) throw new Error('The duration is too long.');
    return c;
  }
  let pos = 0; let y = 0; let mo = 0; let d = 0; let ms = 0;
  for (const m of s.matchAll(TOKEN)) {
    if (m.index !== pos) throw new Error(`gos3 cannot read "${s.slice(pos, m.index)}".`);
    pos = m.index + m[0].length;
    const n = Number(m[1]);
    const u = m[2];
    if (['s', 'sec', 'second', 'seconds'].includes(u)) ms += n * 1e3;
    else if (['m', 'min', 'minute', 'minutes'].includes(u)) ms += n * 6e4;
    else if (['h', 'hr', 'hour', 'hours'].includes(u)) ms += n * 3.6e6;
    else if (['d', 'day', 'days'].includes(u)) d += n;
    else if (['w', 'week', 'weeks'].includes(u)) d += n * 7;
    else if (['M', 'mo', 'month', 'months'].includes(u)) mo += n;
    else if (['y', 'yr', 'year', 'years'].includes(u)) y += n;
    else if (u in GO_UNITS) ms += n * GO_UNITS[u];
    else throw new Error(`"${u}" is not a unit gos3 knows.`);
  }
  if (pos === 0) throw new Error(`gos3 cannot read "${s}".`);
  if (pos !== s.length) throw new Error(`gos3 cannot read "${s.slice(pos)}".`);
  if (!y && !mo && !d && !ms) throw new Error('The duration must be positive.');
  const t = new Date(now);
  t.setFullYear(t.getFullYear() - y, t.getMonth() - mo, t.getDate() - d);
  const c = new Date(t.getTime() - ms);
  if (Number.isNaN(c.getTime()) || c.getFullYear() < 1) throw new Error('The duration is too long.');
  return c;
}

const input = document.getElementById('ret-input');
if (input) {
  const result = document.getElementById('ret-result');
  const from = document.getElementById('ret-from');
  const to = document.getElementById('ret-to');
  const value = document.getElementById('ret-value');
  const dim = document.querySelector('.ret .dim');
  const fmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
  const run = document.querySelector('.dim-run');
  const update = () => {
    const now = new Date();
    const raw = input.value.trim();
    // A folder=duration rule, as in -d daily=14d.
    const eq = raw.indexOf('=');
    const folder = eq > 0 ? raw.slice(0, eq) : '';
    const expr = eq > 0 ? raw.slice(eq + 1) : raw;
    const where = folder ? ` in folder ${folder}` : '';
    try {
      const c = cutoff(now, expr);
      input.removeAttribute('aria-invalid');
      run.classList.remove('is-invalid');
      result.classList.remove('is-error');
      from.textContent = fmt.format(c);
      to.textContent = fmt.format(now);
      value.textContent = expr.trim();
      result.textContent = `gos3 -d ${raw} deletes objects${where} last modified before ${fmt.format(c)}.`;
    } catch (err) {
      input.setAttribute('aria-invalid', 'true');
      run.classList.add('is-invalid');
      result.classList.add('is-error');
      from.textContent = 'no cutoff';
      to.textContent = fmt.format(now);
      value.textContent = '?';
      result.textContent = `Error: ${err.message}`;
    }
  };
  input.addEventListener('input', update);
  update();
  if (dim && 'IntersectionObserver' in window) {
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) { dim.classList.add('is-drawn'); io.disconnect(); }
    }, { threshold: 0.6 });
    io.observe(dim);
  }
}
