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
  return res.json();
}

async function renderView(view) {
  viewTitle.textContent = titles[view] || view;
  if (view === 'overview' || view === 'tokens' || view === 'costs') {
    const data = await api('/api/overview');
    const s = data.summary || {};
    container.innerHTML = `
      <div class="grid">
        <div class="card"><h3>Total Requests</h3><div class="val">${s.total_requests || 0}</div></div>
        <div class="card"><h3>Original Tokens</h3><div class="val">${(s.total_baseline_tokens || 0).toLocaleString()}</div></div>
        <div class="card"><h3>Optimized Tokens</h3><div class="val">${(s.total_optimized_tokens || 0).toLocaleString()}</div></div>
        <div class="card"><h3>Tokens Saved</h3><div class="val" style="color:var(--green)">${(s.total_tokens_saved || 0).toLocaleString()} (${s.avg_reduction_percent || 0}%)</div></div>
        <div class="card"><h3>Actual Cost</h3><div class="val">$${(s.total_actual_cost_usd || 0).toFixed(4)}</div></div>
        <div class="card"><h3>Estimated Savings</h3><div class="val" style="color:var(--green)">$${(s.total_cost_saved_usd || 0).toFixed(4)}</div></div>
      </div>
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
    container.innerHTML = `
      <div class="grid">
        <div class="card"><h3>VS Code Extension</h3><p>Connects to 127.0.0.1:4242 for indexing, optimization, and status bar savings.</p></div>
        <div class="card"><h3>Cursor</h3><p>MCP Server (<code>ojas mcp</code>) + <code>.cursorrules</code> context retrieval.</p></div>
        <div class="card"><h3>Google Antigravity</h3><p>MCP Server (<code>ojas mcp</code>) for AST selection, log distillation, and retrieval.</p></div>
        <div class="card"><h3>Claude Code</h3><p>MCP Server + lifecycle hooks (<code>PreCompact</code> / <code>UserPromptSubmit</code>).</p></div>
      </div>`;
  } else if (view === 'providers') {
    const providers = await api('/api/providers');
    container.innerHTML = `
      <div class="card" style="margin-bottom:16px">
        <h3>Store Provider API Key (OS Keychain)</h3>
        <input id="prov-name" placeholder="openai | anthropic | gemini | deepseek" />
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
          <thead><tr><th>ID</th><th>Model</th><th>Baseline</th><th>Optimized</th><th>Saved</th><th>Methods</th></tr></thead>
          <tbody>${hist.slice().reverse().map(h => `<tr><td>${h.request_id}</td><td>${h.model}</td><td>${h.estimated_baseline_input_tokens}</td><td>${h.optimized_input_tokens}</td><td>${h.tokens_saved} (${h.reduction_percent}%)</td><td>${(h.optimization_methods || []).join(', ')}</td></tr>`).join('') || '<tr><td colspan="6">No requests recorded yet.</td></tr>'}</tbody>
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

renderView('overview');
