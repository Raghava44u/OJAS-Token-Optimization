import * as vscode from 'vscode';
import * as http from 'http';

export function activate(context: vscode.ExtensionContext) {
  const statusBar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 100);
  statusBar.command = 'ojas.openDashboard';
  statusBar.text = '$(zap) OJAS: Ready';
  statusBar.tooltip = 'OJAS-Layer — Make Every Token Count';
  statusBar.show();
  context.subscriptions.push(statusBar);

  const getUrl = () =>
    vscode.workspace.getConfiguration('ojas').get<string>('serviceUrl', 'http://127.0.0.1:4242');

  const refreshSavings = async () => {
    try {
      const data = await requestJSON(`${getUrl()}/api/analytics`, 'GET');
      const saved = data.total_tokens_saved || 0;
      const pct = data.avg_reduction_percent || 0;
      statusBar.text = `$(zap) OJAS: ${saved.toLocaleString()} est. saved (${pct}%)`;
    } catch {
      statusBar.text = '$(zap) OJAS: Offline';
    }
  };

  context.subscriptions.push(
    vscode.commands.registerCommand('ojas.indexWorkspace', async () => {
      const folder = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
      if (!folder) {
        vscode.window.showWarningMessage('Open a workspace folder first.');
        return;
      }
      const res = await requestJSON(`${getUrl()}/api/index`, 'POST', { repo_path: folder });
      vscode.window.showInformationMessage(
        `OJAS indexed ${res.stats?.total_files || 0} files (${res.stats?.total_symbols || 0} symbols).`
      );
      refreshSavings();
    })
  );

  context.subscriptions.push(
    vscode.commands.registerCommand('ojas.optimizeContext', async () => {
      const folder = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
      if (!folder) return;
      const query = await vscode.window.showInputBox({ prompt: 'Describe the coding task for OJAS optimization' });
      if (!query) return;
      const res = await requestJSON(`${getUrl()}/api/optimize`, 'POST', {
        repo_path: folder,
        query,
        environment: 'vscode',
      });
      await vscode.env.clipboard.writeText(res.optimized_context || '');
      vscode.window.showInformationMessage(
        `OJAS optimized context copied (${res.reduction_percent || 0}% token reduction).`
      );
      refreshSavings();
    })
  );

  context.subscriptions.push(
    vscode.commands.registerCommand('ojas.openDashboard', () => {
      vscode.env.openExternal(vscode.Uri.parse(getUrl()));
    })
  );

  refreshSavings();
}

export function deactivate() {}

function requestJSON(urlStr: string, method: string, body?: unknown): Promise<any> {
  return new Promise((resolve, reject) => {
    const u = new URL(urlStr);
    const data = body ? JSON.stringify(body) : undefined;
    const req = http.request(
      {
        hostname: u.hostname,
        port: u.port,
        path: u.pathname,
        method,
        headers: data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {},
      },
      res => {
        let raw = '';
        res.on('data', chunk => (raw += chunk));
        res.on('end', () => {
          try {
            resolve(JSON.parse(raw));
          } catch {
            resolve({});
          }
        });
      }
    );
    req.on('error', reject);
    if (data) req.write(data);
    req.end();
  });
}
