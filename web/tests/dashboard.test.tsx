import { StrictMode } from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { settingsFor } from '../src/ServiceSettings';
import App from '../src/App';
import { api, getSession } from '../src/api';
import type { Action, ActionRun, Activity, Metrics, Node, Service } from '../src/types';

vi.mock('../src/api', () => ({ api: vi.fn(), getSession: vi.fn() }));
const node: Node = { id: 'node', name: 'Elly', color: 'green', ssh_target: 'elly', data_path: '' };
const service: Service = { id: 'service', name: 'Notebook', node_id: node.id, remote_host: '127.0.0.1', remote_port: 8080, scheme: 'http', path: '/', fixed_local_port: null, auto_start_tunnel: false };
const action: Action = { id: 'action', name: 'Check', description: '', steps: [{ name: '', command: 'echo hello', timeout_seconds: 60, on_error: 'stop' }], node_ids: [node.id], confirm_before_run: false };
const initialMetrics: Metrics = { node_id: node.id, status: 'online', stale: false, last_success: '2026-11-01T08:00:00Z', cpu: 20, gpu: 10, temperature_c: 62.4, power_w: 45.67, memory: null, disks: [], errors: {} };
type Request = { path: string; signal?: AbortSignal };
let requests: Request[];
let metric: Metrics;
let runs: ActionRun[];
let nextMetric: Promise<Metrics> | undefined;
let nextNodes: Promise<{ nodes: Node[] }> | undefined;
let savedService: Service;
let serviceDeleted: boolean;
let serviceActivity: Activity;
const metricsCalls = () => requests.filter(request => request.path.endsWith('/metrics'));
const configCalls = () => requests.filter(request => ['/api/nodes', '/api/services'].includes(request.path));
const settle = () => act(async () => { for (let i = 0; i < 12; i++) await Promise.resolve(); });
const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });
function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
async function open(name: string) {
  fireEvent.click(screen.getByRole('button', { name }));
  await settle();
  return within(screen.getByRole('dialog'));
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  requests = []; metric = { ...initialMetrics }; runs = []; nextMetric = undefined; nextNodes = undefined; savedService = { ...service }; serviceDeleted = false; serviceActivity = 'active';
  vi.mocked(getSession).mockResolvedValue({ csrf_token: 'csrf', launch_token: 'launch', version: 'test' });
  vi.mocked(api).mockImplementation(async (path, method = 'GET', body, signal) => {
    requests.push({ path, signal });
    if (path === '/api/nodes') { const result = nextNodes; nextNodes = undefined; return result || { nodes: [node] }; }
    if (path === '/api/services') return { services: serviceDeleted ? [] : [savedService] };
    if (path === '/api/services/service' && method === 'DELETE') { serviceDeleted = true; return; }
    if (path === '/api/service-activity') return { [service.id]: serviceActivity };
    if (path.startsWith('/api/services/service/actions/') && method === 'POST') {
      runs = [{ id: 'run', action_id: 'service:service:restart', action_name: 'Restart notebook', node_id: node.id,
        node_name: node.name, status: 'running', started_at: new Date().toISOString(), duration_ms: 0, error: '', steps: [] }];
      return runs[0];
    }
    if (path.endsWith('/metrics')) { const result = nextMetric; nextMetric = undefined; return result || metric; }
    if (path === '/api/services/service' && method === 'PATCH') { savedService = { ...service, ...body as object }; return savedService; }
    if (path.endsWith('/check')) return { ok: true, code: 'ok', message: 'Ready', steps: [] };
    if (path === '/api/actions') return { actions: [action] };
    if (path.startsWith('/api/action-runs?')) return { runs };
    if (path === '/api/action-runs/run?status_only=1') return { status: runs[0].status };
    if (path === '/api/action-runs/run') return runs[0];
    if (path === '/api/action-runs/run/cancel') { runs = [{ ...runs[0], status: 'cancelled' }]; return runs[0]; }
    throw new Error(`Unexpected request: ${method} ${path}`);
  });
});

it('deletes from settings and keeps unsaved edits when confirmation is cancelled', async () => {
  render(<App />); await settle();
  const tile = within(screen.getByRole('article', { name: 'Notebook' }));
  expect(tile.queryByRole('button', { name: /delete/i })).toBeNull();
  expect(tile.queryByText(/127\.0\.0\.1/)).toBeNull();
  expect(tile.getByRole('img', { name: 'Not monitored' }).title).toBe('Not monitored');
  const create = await open('Add service');
  expect(create.queryByRole('button', { name: 'Delete service' })).toBeNull();
  fireEvent.click(create.getByRole('button', { name: 'Cancel' })); await settle();

  const form = await open('Edit Notebook');
  const name = form.getByLabelText('Name') as HTMLInputElement;
  fireEvent.change(name, { target: { value: 'Unsaved name' } });
  const confirm = () => within(screen.getByRole('dialog', { name: 'Delete this service?' }));
  fireEvent.click(form.getByRole('button', { name: 'Delete service' })); await settle();
  const before = requests.length;
  await advance(35_000);
  expect(requests).toHaveLength(before);
  fireEvent.click(confirm().getByRole('button', { name: 'Cancel' })); await settle();
  expect(name.value).toBe('Unsaved name');
  expect(serviceDeleted).toBe(false);

  fireEvent.click(form.getByRole('button', { name: 'Delete service' })); await settle();
  fireEvent.click(confirm().getByRole('button', { name: 'Delete' })); await settle();
  expect(serviceDeleted).toBe(true);
  expect(screen.queryByRole('article', { name: 'Notebook' })).toBeNull();
});

it('defaults tunnel settings and saves, restores, and clears them from the service editor', async () => {
  render(<App />); await settle();
  let dialog = await open('Add service');
  const fixedPort = () => dialog.getByRole('spinbutton', { name: /Fixed local port/ }) as HTMLInputElement;
  const autoStart = () => dialog.getByRole('checkbox', { name: /Auto-start tunnel/ }) as HTMLInputElement;
  expect(fixedPort().value).toBe('');
  expect(autoStart().checked).toBe(false);
  fireEvent.click(dialog.getByRole('button', { name: 'Cancel' })); await settle();

  dialog = await open('Edit Notebook');
  fireEvent.change(fixedPort(), { target: { value: '18080' } });
  fireEvent.click(autoStart());
  fireEvent.click(dialog.getByRole('button', { name: 'Save changes' })); await settle();
  expect(savedService).toMatchObject({ fixed_local_port: 18080, auto_start_tunnel: true });

  dialog = await open('Edit Notebook');
  expect(fixedPort().value).toBe('18080');
  expect(autoStart().checked).toBe(true);
  fireEvent.change(fixedPort(), { target: { value: '' } });
  fireEvent.click(autoStart());
  fireEvent.click(dialog.getByRole('button', { name: 'Save changes' })); await settle();
  expect(savedService).toMatchObject({ fixed_local_port: null, auto_start_tunnel: false });
});

it('saves a service-specific action, hides Open and confirms the command on the tile', async () => {
  render(<App />); await settle();
  const openLink = screen.getByRole('link', { name: 'Open Notebook' });
  expect(openLink.getAttribute('href')).toContain('token=launch');
  expect(openLink.textContent).toBe('Open');
  const dialog = await open('Edit Notebook');
  fireEvent.change(dialog.getByLabelText(/Check command/), { target: { value: 'check-notebook' } });
  fireEvent.change(dialog.getByLabelText('Polling interval (seconds)'), { target: { value: '3600' } });
  fireEvent.click(dialog.getByText('Open', { selector: 'summary' }));
  fireEvent.click(dialog.getByLabelText('Show on tile'));
  fireEvent.click(dialog.getByRole('button', { name: /Create action/ }));
  const editor = within(dialog.getByLabelText('Action name').closest('details')!);
  fireEvent.change(editor.getByLabelText('Action name'), { target: { value: 'Restart notebook' } });
  const selectIcon = (icon: string) => fireEvent.change(editor.getByLabelText('Button icon'), { target: { value: icon } });
  const svg = '<svg xmlns="http://www.w3.org/2000/svg"><circle r="8"/></svg>';
  selectIcon('custom');
  fireEvent.change(editor.getByLabelText('Custom SVG'), { target: { value: svg } });
  selectIcon('restart');
  selectIcon('custom');
  expect((editor.getByLabelText('Custom SVG') as HTMLTextAreaElement).value).toBe(svg);
  fireEvent.change(editor.getByLabelText('Icon color'), { target: { value: '#abcdef' } });
  fireEvent.change(editor.getByLabelText('Command'), { target: { value: 'restart-notebook' } });
  fireEvent.click(editor.getByLabelText('Ask for confirmation before running'));
  fireEvent.click(dialog.getByRole('button', { name: 'Save changes' })); await settle();
  expect(savedService.settings).toMatchObject({ open: { hidden: true }, check_command: 'check-notebook', interval_seconds: 3600,
    actions: [{ svg, color: '#abcdef', name: 'Restart notebook', confirm_before_run: true }] });
  expect(screen.queryByRole('link', { name: 'Open Notebook' })).toBeNull();
  const status = screen.getByRole('img', { name: 'Active' });
  expect(status.title).toBe('Active');
  expect(screen.queryByText('Active')).toBeNull();
  const tile = within(screen.getByRole('article', { name: 'Notebook' }));
  fireEvent.click(tile.getByRole('button', { name: 'Restart notebook' }));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(tile.getByText('Run this action?')).toBeTruthy();
  expect(tile.getByText('restart-notebook')).toBeTruthy();
  expect(requests.filter(request => request.path.endsWith('/runs'))).toHaveLength(0);
  fireEvent.click(tile.getByRole('button', { name: 'Run' })); await settle();
  expect(api).toHaveBeenCalledWith(`/api/services/service/actions/${savedService.settings?.actions[0].id}/runs`, 'POST', { confirmed: true }, expect.any(AbortSignal));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect((tile.getByRole('button', { name: 'Restart notebook' }) as HTMLButtonElement).disabled).toBe(true);

  const activityCalls = () => requests.filter(request => request.path === '/api/service-activity').length;
  const before = activityCalls();
  await advance(500);
  expect(activityCalls()).toBe(before);
  runs[0].status = 'success';
  serviceActivity = 'pending';
  await advance(500);
  expect(activityCalls()).toBe(before + 1);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(tile.getByRole('img', { name: 'Checking…' })).toBeTruthy();
  expect(screen.getByText('Restart notebook · Success')).toBeTruthy();

  serviceActivity = 'inactive';
  await advance(3000);
  expect(tile.getByRole('img', { name: 'Inactive' })).toBeTruthy();
});

it('starts a service action directly when confirmation is disabled', async () => {
  savedService.settings = { ...settingsFor(), actions: [{
    id: 'restart', name: 'Restart notebook', steps: action.steps, svg: '', color: '',
    hidden: false, confirm_before_run: false,
  }] };
  render(<App />); await settle();
  fireEvent.click(screen.getByRole('button', { name: 'Restart notebook' })); await settle();
  expect(api).toHaveBeenCalledWith('/api/services/service/actions/restart/runs', 'POST', { confirmed: false }, expect.any(AbortSignal));
  runs[0].status = 'failed';
  await advance(500);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(screen.queryByText('Run this action?')).toBeNull();
  expect(screen.getByRole('alert').textContent).toContain('Restart notebook · Failed');
});

describe('dashboard polling', () => {
  it.each([[1, 3000], [90, 90_000]])('uses the activity schedule for a %i-second probe', async (interval, delay) => {
    savedService.settings = { ...settingsFor(), check_command: 'probe', interval_seconds: interval };
    const activityCalls = () => requests.filter(request => request.path === '/api/service-activity').length;
    render(<App />); await settle();
    expect(activityCalls()).toBe(1);
    await advance(delay - 1);
    expect(activityCalls()).toBe(1);
    await advance(1);
    expect(activityCalls()).toBe(2);
  });

  it('keeps both sensor slots visible when one sensor is unavailable', async () => {
    metric = { ...metric, temperature_c: null, power_w: 0, errors: { temperature: 'Not supported' } };
    render(<App />); await settle();
    expect(screen.getByText('Device Temp').parentElement?.textContent).toContain('N/A');
    expect(screen.getByText('Device Power').parentElement?.textContent).toContain('0.0 W');
    expect(screen.getByText('Device Temp').parentElement?.title).toBe('Not supported');
  });

  it('updates only metrics on the normal timer and keeps the workspace visible', async () => {
    render(<App />); await settle();
    expect(screen.getByText('62 °C')).toBeTruthy();
    expect(screen.getByText('45.7 W')).toBeTruthy();
    const configs = configCalls().length;
    metric = { ...metric, temperature_c: 0, power_w: 0 };
    await advance(10_000);
    expect(metricsCalls()).toHaveLength(2);
    expect(configCalls()).toHaveLength(configs);
    expect(getSession).toHaveBeenCalledTimes(1);
    expect(screen.getByText('0 °C')).toBeTruthy();
    expect(screen.getByText('0.0 W')).toBeTruthy();
    expect(screen.queryByText('Loading your workspace…')).toBeNull();
  });

  it.each(['Add node', 'Edit Elly', 'Delete Elly', 'Add service', 'Edit Notebook', 'SSH setup', 'Actions'])(
    'pauses throughout %s and refreshes exactly once on close', async name => {
      render(<App />); await settle();
      const dialog = await open(name);
      const before = requests.length;
      await advance(35_000);
      expect(requests).toHaveLength(before);
      expect(screen.getByText('Dashboard updates paused while this window is open.')).toBeTruthy();
      fireEvent.click(dialog.getByRole('button', { name: 'Close' }));
      await settle();
      expect(metricsCalls()).toHaveLength(2);
      await advance(9_999);
      expect(metricsCalls()).toHaveLength(2);
      await advance(1);
      expect(metricsCalls()).toHaveLength(3);
    },
  );

  it.each(['success', 'failure'])('ignores a late metrics %s after the editor opens', async outcome => {
    render(<App />); await settle();
    const pending = deferred<Metrics>(); nextMetric = pending.promise;
    await advance(10_000);
    const inFlight = metricsCalls().at(-1)!;
    const dialog = await open('Edit Notebook');
    expect(inFlight.signal?.aborted).toBe(true);
    const input = dialog.getByLabelText('Name') as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'Unfinished name' } });
    input.focus(); input.setSelectionRange(3, 8);
    if (outcome === 'success') pending.resolve({ ...metric, temperature_c: 99 });
    else pending.reject(new Error('Late failure'));
    await settle(); await advance(30_000);
    expect(input.value).toBe('Unfinished name');
    expect(document.activeElement).toBe(input);
    expect([input.selectionStart, input.selectionEnd]).toEqual([3, 8]);
    expect(screen.queryByText('99 °C')).toBeNull();
    expect(screen.queryByText('Late failure')).toBeNull();
    expect(metricsCalls()).toHaveLength(2);
  });

  it('ignores late configuration and does not overlap manual refreshes', async () => {
    render(<App />); await settle();
    const pending = deferred<{ nodes: Node[] }>(); nextNodes = pending.promise;
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await settle();
    const inFlight = requests.filter(request => request.path === '/api/nodes').at(-1)!;
    const dialog = await open('Edit Notebook');
    expect(inFlight.signal?.aborted).toBe(true);
    pending.resolve({ nodes: [] }); await settle();
    expect(screen.queryByText('Make yourself at home.')).toBeNull();
    fireEvent.click(dialog.getByRole('button', { name: 'Cancel' })); await settle();
    expect(metricsCalls()).toHaveLength(2);
    await advance(10_000);
    expect(metricsCalls()).toHaveLength(3);
  });

  it('saves input and resumes one cycle without accumulating timer ticks', async () => {
    render(<App />); await settle();
    const dialog = await open('Edit Notebook');
    fireEvent.change(dialog.getByLabelText('Name'), { target: { value: 'New notebook' } });
    await advance(60_000);
    fireEvent.click(dialog.getByRole('button', { name: 'Save changes' })); await settle();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByRole('heading', { name: 'New notebook' })).toBeTruthy();
    expect(metricsCalls()).toHaveLength(2);
    await advance(10_000);
    expect(metricsCalls()).toHaveLength(3);
  });

  it('keeps Action edits intact while active run polling and cancellation continue', async () => {
    runs = [{ id: 'run', action_id: action.id, action_name: action.name, node_id: node.id, node_name: node.name, status: 'running', started_at: '2026-11-01T08:00:00Z', duration_ms: 0, error: '', steps: [] }];
    render(<App />); await settle();
    let dialog = await open('Actions');
    fireEvent.click(dialog.getByRole('button', { name: 'Edit' })); await settle();
    const input = dialog.getByLabelText('Command') as HTMLTextAreaElement;
    fireEvent.change(input, { target: { value: 'echo edited\nprintf done' } });
    input.focus(); input.setSelectionRange(5, 11);
    await advance(20_000);
    expect(input.value).toBe('echo edited\nprintf done');
    expect(document.activeElement).toBe(input);
    expect([input.selectionStart, input.selectionEnd]).toEqual([5, 11]);
    expect(metricsCalls()).toHaveLength(1);
    expect(requests.filter(request => request.path === '/api/action-runs/run').length).toBeGreaterThan(2);
    fireEvent.click(dialog.getByRole('button', { name: 'Cancel' })); await settle();
    fireEvent.click(dialog.getByRole('button', { name: 'View run' })); await settle();
    dialog = within(screen.getByRole('dialog'));
    fireEvent.click(dialog.getByRole('button', { name: 'Cancel run' })); await settle();
    expect(requests.some(request => request.path.endsWith('/cancel'))).toBe(true);
    expect(dialog.getByText('Cancelled')).toBeTruthy();
    expect(metricsCalls()).toHaveLength(1);
  });

  it('has one live polling loop under StrictMode and cancels it on unmount', async () => {
    const app = render(<StrictMode><App /></StrictMode>); await settle();
    expect(metricsCalls()).toHaveLength(1);
    await advance(20_000);
    expect(metricsCalls()).toHaveLength(3);
    const pending = deferred<Metrics>(); nextMetric = pending.promise;
    await advance(10_000);
    const inFlight = metricsCalls().at(-1)!;
    app.unmount();
    expect(inFlight.signal?.aborted).toBe(true);
    pending.resolve(metric); await settle(); await advance(30_000);
    expect(metricsCalls()).toHaveLength(4);
  });

  it('waits for a slow metrics request before scheduling the next tick', async () => {
    render(<App />); await settle();
    const pending = deferred<Metrics>(); nextMetric = pending.promise;
    await advance(30_000);
    expect(metricsCalls()).toHaveLength(2);
    pending.resolve(metric); await settle();
    await advance(9_999);
    expect(metricsCalls()).toHaveLength(2);
    await advance(1);
    expect(metricsCalls()).toHaveLength(3);
  });
});
