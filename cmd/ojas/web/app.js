const container = document.getElementById('view-container');
const viewTitle = document.getElementById('view-title');

const titles = {
  overview: 'Overview',
  repos: 'Repository Management',
  indexing: 'AST Indexing Status',
  integrations: 'Integrations',
  providers: 'AI Providers',
  tokens: 'Token Analytics',
  costs: 'Cost Analytics',
  history: 'Request History',
  breakdown: 'Optimization Breakdown',
  commands: 'Command Optimization',
  tasks: 'Task Analytics',
  settings: 'Settings',
  security: 'Security & Privacy',
  logs: 'Logs & Diagnostics',
};

document.querySelectorAll('#nav button').forEach(btn => {
  btn.addEventListener('click', () => {
    document.querySelectorAll('#nav button').forEach(b => b.classList.remove('active'));
    btn.classList.add('active');
    renderView(btn.dataset.view);
  });
});

async function api(path, opts) {
  const res = await fetch(path, opts);
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || 'Request failed');
  return body;
}

async function renderView(view) {
  viewTitle.textContent = titles[view] || view;
  if (view === 'overview' || view === 'tokens' || view === 'costs') {
    const data = await api('/api/overview');
    const s = data.summary || {};
    container.innerHTML = `
      <div class="grid">
        <div class="card"><h3>Total Requests</h3><div class="val">${s.total_requests || 0}</div></div>
        <div class="card"><h3>Estimated Original Tokens</h3><div class="val">${(s.total_baseline_tokens || 0).toLocaleString()}</div></div>
        <div class="card"><h3>Estimated Optimized Tokens</h3><div class="val">${(s.total_optimized_tokens || 0).toLocaleString()}</div></div>
        <div class="card"><h3>Estimated Tokens Saved</h3><div class="val" style="color:var(--green)">${(s.total_tokens_saved || 0).toLocaleString()} (${s.avg_reduction_percent || 0}%)</div></div>
        <div class="card"><h3>Provider-reported input</h3><div class="val">${s.input_reports ? s.provider_reported_input_tokens.toLocaleString() : 'Unavailable'}</div>From ${s.input_reports || 0} reports</div>
        <div class="card"><h3>Provider-reported output</h3><div class="val">${s.output_reports ? s.provider_reported_output_tokens.toLocaleString() : 'Unavailable'}</div>From ${s.output_reports || 0} reports</div>
        <div class="card"><h3>Verified API cost</h3><div class="val">Unavailable</div>No billing records connected</div>
      </div>
      <p>Estimates compare local context before and after optimization. MCP and hooks cannot confirm model usage or subscription savings.</p>
      <div class="card"><h3>Local Gateway Endpoint</h3><pre>${data.gateway}</pre></div>
    `;
  } else if (view === 'repos' || view === 'indexing') {
    const repos = await api('/api/repos');
    container.innerHTML = `
      <div class="card" style="margin-bottom:16px">
        <h3>Connect &amp; Index Local Repository</h3>
        <input id="repo-path" placeholder="/path/to/your/repository" />
        <button class="primary" onclick="indexRepo()">Index Repository</button>
      </div>
      <div class="card">
        <h3>Indexed Repositories</h3>
        <table>
          <thead><tr><th>Name</th><th>Path</th><th>Status</th><th>Files</th><th>Symbols</th></tr></thead>
          <tbody>${(repos || []).map(r => `<tr><td>${r.name}</td><td>${r.path}</td><td>${r.status}</td><td>${r.total_files}</td><td>${r.total_symbols}</td></tr>`).join('') || '<tr><td colspan="5">No repositories indexed yet.</td></tr>'}</tbody>
        </table>
      </div>`;
  } else if (view === 'integrations') {
    await renderIntegrations();
  } else if (view === 'providers') {
    const providers = await api('/api/providers');
    container.innerHTML = `
      <div class="card" style="margin-bottom:16px">
        <h3>Optional API gateway only</h3>
        <p>Editor MCP tools and hooks use your existing account. They need no provider key. Only store a separate API credential here for direct gateway requests.</p>
        <input id="prov-name" placeholder="openai | gemini | deepseek | custom" />
        <input id="prov-key" type="password" placeholder="Paste API key (stored in OS Keychain)" />
        <button class="primary" onclick="saveProvider()">Save to OS Keychain</button>
      </div>
      <div class="card">
        <h3>Configured Providers</h3>
        <table><thead><tr><th>Provider</th><th>Key Stored</th></tr></thead>
        <tbody>${providers.map(p => `<tr><td>${p.provider}</td><td>${p.configured ? 'Configured (OS Keychain)' : 'Not set'}</td></tr>`).join('')}</tbody></table>
      </div>`;
  } else if (view === 'history' || view === 'breakdown') {
    const hist = (await api('/api/history')) || [];
    container.innerHTML = `
      <div class="card">
        <h3>Request History &amp; Applied Optimizations</h3>
        <table>
          <thead><tr><th>ID</th><th>Model</th><th>Est. original</th><th>Est. optimized</th><th>Estimated saved</th><th>Methods</th></tr></thead>
          <tbody>${hist.slice().reverse().map(h => `<tr><td>${h.request_id}</td><td>${h.model || 'Undisclosed'}</td><td>${h.estimated_baseline_input_tokens}</td><td>${h.optimized_input_tokens}</td><td>${h.tokens_saved} (${h.reduction_percent}%)</td><td>${(h.optimization_methods || []).join(', ')}</td></tr>`).join('') || '<tr><td colspan="6">No requests recorded yet.</td></tr>'}</tbody>
        </table>
      </div>`;
  } else if (view === 'security') {
    container.innerHTML = `
      <div class="card">
        <h3>Local-First Security &amp; Privacy Controls</h3>
        <p>Source code and AST indexes stay 100% local. Secrets are redacted before LLM transmission. Keys are stored in OS Keychain / Credential Manager.</p>
        <button class="primary" onclick="clearData('history')">Delete Request History</button>
        <button class="primary" style="background:#dc2626;margin-left:8px" onclick="clearData('indexes')">Delete Local Indexes</button>
      </div>`;
  } else if (view === 'logs') {
    container.innerHTML = `
      <div class="card">
        <h3>Log Distiller Diagnostics</h3>
        <textarea id="raw-log" rows="6" placeholder="Paste raw terminal/test output to preview Log Distiller..."></textarea>
        <button class="primary" onclick="testDistill()">Distill Log</button>
        <pre id="distill-out"></pre>
      </div>`;
  } else if (view === 'commands') {
    const [cmdSum, filters] = await Promise.all([api('/api/commands'), api('/api/filters')]);
    container.innerHTML = `
      <div class="grid">
        <div class="card"><h3>Commands Processed</h3><div class="val">${cmdSum.total_processed || 0}</div></div>
        <div class="card"><h3>Optimized</h3><div class="val" style="color:var(--green)">${cmdSum.total_optimized || 0}</div></div>
        <div class="card"><h3>Bypassed / Fallbacks</h3><div class="val">${(cmdSum.total_bypassed || 0) + (cmdSum.fallback_count || 0)}</div></div>
        <div class="card"><h3>Avg Latency</h3><div class="val">${cmdSum.avg_latency_ms || 0} ms</div></div>
      </div>
      <div class="card" style="margin-bottom:16px">
        <h3>Command-Level Savings</h3>
        <table>
          <thead><tr><th>Command</th><th>Filter</th><th>Processed</th><th>Saved Tokens</th><th>Reduction</th><th>Latency</th></tr></thead>
          <tbody>${(cmdSum.commands || []).map(c => `<tr><td>${c.command}</td><td>${c.filter_used}</td><td>${c.processed}</td><td>${c.tokens_saved}</td><td>${c.reduction_percent}%</td><td>${c.avg_latency_ms} ms</td></tr>`).join('') || '<tr><td colspan="6">No commands recorded yet.</td></tr>'}</tbody>
        </table>
      </div>
      <div class="card">
        <h3>Built-in Filters (${(filters || []).length})</h3>
        <table>
          <thead><tr><th>Name</th><th>Category</th><th>Description</th></tr></thead>
          <tbody>${(filters || []).map(f => `<tr><td><code>${f.name}</code></td><td>${f.category}</td><td>${f.description}</td></tr>`).join('')}</tbody>
        </table>
      </div>`;
  } else if (view === 'tasks') {
    const t = await api('/api/tasks');
    container.innerHTML = `
      <div class="grid">
        <div class="card"><h3>Tasks Tracked</h3><div class="val">${t.total_tasks || 0}</div></div>
        <div class="card"><h3>Model Calls</h3><div class="val">${t.total_model_calls || 0}</div></div>
        <div class="card"><h3>Repeated Tools</h3><div class="val">${t.total_repeated_tools || 0}</div></div>
        <div class="card"><h3>Regressions Detected</h3><div class="val">${t.regression_count || 0}</div></div>
      </div>
      ${(t.recommendations || []).length ? `<div class="card" style="margin-bottom:16px"><h3>Diagnostics</h3><ul>${t.recommendations.map(r => `<li>${r}</li>`).join('')}</ul></div>` : ''}
      <div class="card">
        <h3>Task Breakdown</h3>
        <table>
          <thead><tr><th>Task ID</th><th>Model Calls</th><th>Tool Calls</th><th>Repeats</th><th>Failed Ops</th><th>Est. Saved</th><th>Status</th></tr></thead>
          <tbody>${(t.tasks || []).map(x => `<tr><td>${x.task_id}</td><td>${x.model_calls}</td><td>${x.tool_calls}</td><td>${x.repeated_tools}</td><td>${x.failed_ops}</td><td>${x.estimated_saved}</td><td>${x.increased_consumption ? 'Regression' : 'OK'}</td></tr>`).join('') || '<tr><td colspan="7">No task telemetry recorded yet.</td></tr>'}</tbody>
        </table>
      </div>`;
  } else if (view === 'settings') {
    const cfg = await api('/api/settings');
    container.innerHTML = `
      <div class="card">
        <h3>Local Optimization Settings</h3>
        <p>Stored locally in <code>~/.ojas/settings.json</code>. Does not activate editor hooks or modify system configurations.</p>
        <label><input type="checkbox" id="cfg-repo" ${cfg.repo_optimization ? 'checked' : ''} /> Repository optimization</label><br/>
        <label><input type="checkbox" id="cfg-cmd" ${cfg.command_optimization ? 'checked' : ''} /> Command output optimization</label><br/>
        <label><input type="checkbox" id="cfg-cons" ${cfg.conservative_compression ? 'checked' : ''} /> Conservative compression</label><br/>
        <label><input type="checkbox" id="cfg-rec" ${cfg.raw_output_retention ? 'checked' : ''} /> Raw-output recovery retention</label><br/>
        <label><input type="checkbox" id="cfg-ana" ${cfg.analytics_enabled ? 'checked' : ''} /> Local analytics</label><br/>
        <input id="cfg-bypass" value="${cfg.bypass_rules || ''}" placeholder="Bypass flags" style="margin-top:8px" />
        <button class="primary" onclick="saveSettings()">Save Settings</button>
      </div>`;
  } else {
    container.innerHTML = `<div class="card"><h3>Settings</h3><p>Gateway Address: <code>127.0.0.1:4242</code> | Local Store: <code>~/.ojas</code></p></div>`;
  }
}

window.indexRepo = async () => {
  const repo_path = document.getElementById('repo-path').value;
  await api('/api/index', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({ repo_path }) });
  renderView('repos');
};

window.saveProvider = async () => {
  const provider = document.getElementById('prov-name').value;
  const api_key = document.getElementById('prov-key').value;
  await api('/api/providers', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({ provider, api_key }) });
  renderView('providers');
};

window.clearData = async (target) => {
  await api('/api/security/clear', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({ target }) });
  alert('Cleared ' + target);
};

window.testDistill = async () => {
  const raw_log = document.getElementById('raw-log').value;
  const res = await api('/api/distill', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({ raw_log }) });
  document.getElementById('distill-out').textContent = JSON.stringify(res, null, 2);
};

window.saveSettings = async () => {
  const body = {
    repo_optimization: document.getElementById('cfg-repo').checked,
    command_optimization: document.getElementById('cfg-cmd').checked,
    conservative_compression: document.getElementById('cfg-cons').checked,
    raw_output_retention: document.getElementById('cfg-rec').checked,
    analytics_enabled: document.getElementById('cfg-ana').checked,
    bypass_rules: document.getElementById('cfg-bypass').value,
  };
  await api('/api/settings', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify(body) });
  alert('Settings saved locally.');
};

async function renderIntegrations() {
  const element = (tag, text, className) => {
    const el = document.createElement(tag);
    el.textContent = text;
    if (className) el.className = className;
    return el;
  };
  const intro = element('p', 'Connect local coding apps to OJAS-Layer. MCP tools run on demand and use your existing coding app account and model.', 'integration-intro');
  const info = element('p', 'The local gateway optimizes requests from clients explicitly configured to use it. An MCP connection does not redirect AI requests.');
  const grid = element('div', '', 'grid');
  container.replaceChildren(intro, info, grid);
  try {
    const clients = await api('/api/integrations');
    if (!grid.isConnected) return;
    for (const client of clients) {
      const card = element('section', '', 'card integration-card');
      const status = element('p', client.state, 'integration-state');
      status.setAttribute('role', 'status');
      const message = element('p', client.message || client.next);
      const actions = element('div', '', 'integration-actions');
      const registered = client.state === 'configured';
      card.append(element('h3', client.name), element('p', (client.installed ? 'Detected' : 'Installation not detected') + ' · ' + client.method), status, message);
      const details = element('details', '');
      details.append(element('summary', 'Troubleshooting'), element('p', client.next), element('code', client.path));
      function button(label, action, enabled) {
        const control = element('button', label, action === 'connect' ? 'primary' : '');
        control.disabled = !enabled;
        control.addEventListener('click', async () => {
          const buttons = [...actions.querySelectorAll('button')];
          const disabled = buttons.map(b => b.disabled);
          buttons.forEach(b => b.disabled = true);
          status.textContent = 'Checking…';
          let changed = false;
          try {
            const result = await api('/api/integrations', {
              method: 'POST',
              headers: {'Content-Type': 'application/json', 'X-OJAS-Dashboard': '1'},
              body: JSON.stringify({client: client.id, action})
            });
            changed = action !== 'test';
            status.textContent = result.state;
            if (result.tools) message.textContent = result.tools.length + ' tools verified over MCP ' + result.protocol + '. ' + result.next;
            if (changed && grid.isConnected) {
              await renderIntegrations();
              const resultLine = element('p', client.name + ' · ' + result.state + (result.tools ? ' · ' + result.tools.length + ' tools verified' : ''));
              resultLine.setAttribute('role', 'status');
              if (viewTitle.textContent === 'Integrations') container.prepend(resultLine);
            }
          } catch (error) {
            status.textContent = 'Action needs attention';
            message.textContent = error.message;
          } finally {
            buttons.forEach((b, i) => b.disabled = disabled[i]);
          }
        });
        actions.append(control);
      }
      button('Connect', 'connect', client.installed && client.state === 'not configured');
      button('Test connection', 'test', registered);
      button('Disconnect', 'disconnect', client.managed);
      card.append(actions, details);
      grid.append(card);
    }
  } catch (error) {
    if (grid.isConnected) grid.append(element('p', error.message));
  }
}

const firstView = location.hash === '#integrations' ? 'integrations' : 'overview';
if (firstView === 'integrations') {
  document.querySelector('#nav .active')?.classList.remove('active');
  document.querySelector('[data-view="integrations"]')?.classList.add('active');
}
renderView(firstView);
