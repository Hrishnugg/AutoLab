import { fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup } from '@testing-library/react';
import { renderWithQuery } from '@/test/route-harness';

const { apiMockState, routerState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
  routerState: { params: {} as Record<string, string> },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({
  useParams: () => routerState.params,
}));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => {
  apiMockState.handlers = {};
  apiMockState.error = null;
  routerState.params = {};
});
afterEach(cleanup);

describe('EngineerSessionsPage', () => {
  it('renders an empty list state', async () => {
    apiMockState.handlers['/api/v1/engineer-sessions'] = { sessions: [] };
    const { EngineerSessionsPage } = await import('./index');

    renderWithQuery(<EngineerSessionsPage />);

    expect(await screen.findByText('Engineer Sessions')).toBeDefined();
    expect(await screen.findByText('No engineer sessions recorded yet')).toBeDefined();
  });

  it('renders a filtered-list style row', async () => {
    apiMockState.handlers['/api/v1/engineer-sessions'] = {
      sessions: [sessionPayload({ id: 's2', status: 'blocked', experiment_name: 'latent-cache-sweep', latest_critic_verdict: 'block' })],
    };
    const { EngineerSessionsPage } = await import('./index');

    renderWithQuery(<EngineerSessionsPage />);

    expect(await screen.findByText('latent-cache-sweep')).toBeDefined();
    expect(await screen.findByText('block')).toBeDefined();
    expect(screen.getAllByText('Status').length).toBeGreaterThan(0);
  });
});

describe('EngineerSessionDetailPage', () => {
  it('renders session detail with selected iteration critic review and tool calls', async () => {
    routerState.params = { sessionId: 's1' };
    apiMockState.handlers = detailHandlers();
    const { EngineerSessionDetailPage } = await import('./$sessionId');

    renderWithQuery(<EngineerSessionDetailPage />);

    expect(await screen.findByText('attention-routing-v2')).toBeDefined();
    expect(await screen.findByText('Implementation is launchable.')).toBeDefined();
    expect(await screen.findByText('autolab_fetch_proposal_context')).toBeDefined();
  });

  it('switches iterations and expands tool calls', async () => {
    routerState.params = { sessionId: 's1' };
    apiMockState.handlers = detailHandlers();
    const { EngineerSessionDetailPage } = await import('./$sessionId');

    renderWithQuery(<EngineerSessionDetailPage />);

    fireEvent.click(await screen.findByText('plan'));
    expect(await screen.findByText('Needs stronger baseline.')).toBeDefined();

    fireEvent.click(await screen.findByText('python_train'));
    expect(await screen.findByText('Output excerpt')).toBeDefined();
    expect(await screen.findByText('epoch=1 accuracy=0.84')).toBeDefined();
  });
});

function detailHandlers() {
  return {
    '/api/v1/engineer-sessions/s1/iterations': {
      iterations: [
        iterationPayload({ id: 'it1', iteration_number: 1, mode: 'plan', critic_verdict: 'revise' }),
        iterationPayload({ id: 'it2', iteration_number: 2, mode: 'build', critic_verdict: 'launch_full' }),
      ],
    },
    '/api/v1/engineer-iterations/it1/critic-reviews': {
      reviews: [reviewPayload({ iteration_id: 'it1', verdict: 'revise', summary: 'Needs stronger baseline.' })],
    },
    '/api/v1/engineer-iterations/it1/tool-calls': {
      tool_calls: [toolCallPayload({ id: 'tc2', iteration_id: 'it1', tool_name: 'python_train', output_truncated: 'epoch=1 accuracy=0.84' })],
    },
    '/api/v1/engineer-iterations/it2/critic-reviews': {
      reviews: [reviewPayload({ iteration_id: 'it2', verdict: 'launch_full', summary: 'Implementation is launchable.' })],
    },
    '/api/v1/engineer-iterations/it2/tool-calls': {
      tool_calls: [toolCallPayload({ id: 'tc1', iteration_id: 'it2', tool_name: 'autolab_fetch_proposal_context' })],
    },
    '/api/v1/engineer-sessions/s1': {
      session: sessionPayload({ id: 's1' }),
    },
  };
}

function sessionPayload(overrides: Record<string, unknown> = {}) {
  return {
    id: 's1',
    experiment_id: 'e1',
    experiment_name: 'attention-routing-v2',
    experiment_status: 'running',
    opencode_version: 'v1.4.11',
    opencode_session_id: 'oc_sess_2483',
    status: 'running',
    terminal_reason: '',
    iteration_count: 2,
    total_tokens_in: 32000,
    total_tokens_out: 16000,
    total_cost_cents: 142,
    disk_bytes_peak: 4096,
    metadata: {},
    workspace_path: '/research/moe/exp',
    workspace_git_root: '/research/moe/exp',
    latest_iteration_id: 'it2',
    latest_iteration_number: 2,
    latest_iteration_status: 'ready_for_review',
    latest_critic_verdict: 'launch_full',
    started_at: '2026-04-29T00:00:00Z',
    created_at: '2026-04-29T00:00:00Z',
    updated_at: '2026-04-29T00:00:00Z',
    ...overrides,
  };
}

function iterationPayload(overrides: Record<string, unknown> = {}) {
  return {
    id: 'it2',
    session_id: 's1',
    iteration_number: 2,
    status: 'ready_for_review',
    mode: 'build',
    ready_git_sha: 'deadbeef',
    ready_git_tag: 'iter-2-ready',
    scratchpad: '',
    critic_verdict: 'launch_full',
    tokens_in: 10,
    tokens_out: 20,
    cost_cents: 30,
    turn_count: 2,
    tool_call_count: 1,
    metadata: {},
    started_at: '2026-04-29T00:00:00Z',
    created_at: '2026-04-29T00:00:00Z',
    updated_at: '2026-04-29T00:00:00Z',
    ...overrides,
  };
}

function reviewPayload({ iteration_id = 'it2', verdict = 'launch_full', summary = 'Implementation is launchable.' }) {
  return {
    id: `cr-${iteration_id}`,
    iteration_id,
    reviewed_git_sha: 'deadbeef',
    review_stage: 'pre_launch',
    verdict,
    feedback: { summary, next_steps: ['launch reviewed workspace'] },
    confidence: 0.91,
    flagged_issues: [{ severity: 'minor', message: 'document seed' }],
    created_at: '2026-04-29T00:00:00Z',
  };
}

function toolCallPayload(overrides: Record<string, unknown> = {}) {
  return {
    id: 'tc1',
    iteration_id: 'it2',
    opencode_message_id: 'm1',
    opencode_part_id: 'p1',
    tool_name: 'autolab_fetch_proposal_context',
    tool_source: 'mcp_autolab',
    status: 'completed',
    input_json: {},
    output_truncated: 'ok',
    output_bytes_total: 2,
    error_message: '',
    duration_ms: 125,
    started_at: '2026-04-29T00:00:00Z',
    finished_at: '2026-04-29T00:00:01Z',
    ...overrides,
  };
}
