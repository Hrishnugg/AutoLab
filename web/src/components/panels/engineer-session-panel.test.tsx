import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { renderWithQuery } from '@/test/route-harness';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => {
  apiMockState.handlers = {};
  apiMockState.error = null;
});

afterEach(cleanup);

describe('EngineerSessionPanel', () => {
  it('renders no-session state', async () => {
    apiMockState.handlers['/api/v1/experiments/e1/engineer-session'] = { session: null };
    const { EngineerSessionPanel } = await import('./engineer-session-panel');

    renderWithQuery(<EngineerSessionPanel experimentId="e1" />);

    await waitFor(() => {
      expect(screen.getByText(/No Engineer v2 session/i)).toBeTruthy();
    });
  });

  it('renders session summary, latest iteration, critic verdict, and tool calls', async () => {
    apiMockState.handlers['/api/v1/experiments/e1/engineer-session'] = {
      session: {
        id: 's1',
        experiment_id: 'e1',
        opencode_version: 'v1.4.11',
        opencode_session_id: 'opencode-session-1',
        status: 'running',
        terminal_reason: '',
        iteration_count: 2,
        total_tokens_in: 100,
        total_tokens_out: 50,
        total_cost_cents: 123,
        disk_bytes_peak: 4096,
        metadata: {},
        workspace_path: '/tmp/autolab/thread/experiment',
        workspace_git_root: '/tmp/autolab/thread/experiment',
        started_at: '2026-04-29T00:00:00Z',
        created_at: '2026-04-29T00:00:00Z',
        updated_at: '2026-04-29T00:00:00Z',
      },
    };
    apiMockState.handlers['/api/v1/engineer-sessions/s1/iterations'] = {
      iterations: [
        engineerIteration('it1', 1, 'revise', 25),
        engineerIteration('it2', 2, 'launch_full', 30),
      ],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it2/critic-reviews'] = {
      reviews: [{
        id: 'cr2',
        iteration_id: 'it2',
        reviewed_git_sha: 'feedface',
        review_stage: 'pre_launch',
        verdict: 'launch_full',
        feedback: { summary: 'Ready to launch.', next_steps: ['run the full provider job'] },
        confidence: 0.92,
        flagged_issues: [{ severity: 'minor', message: 'document random seed' }],
        created_at: '2026-04-29T00:00:00Z',
      }],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it2/tool-calls'] = {
      tool_calls: [{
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
      }],
    };
    const { EngineerSessionPanel } = await import('./engineer-session-panel');

    renderWithQuery(<EngineerSessionPanel experimentId="e1" />);

    await waitFor(() => {
      expect(screen.getAllByText('/tmp/autolab/thread/experiment').length).toBeGreaterThan(0);
      expect(screen.getByText('Ready to launch.')).toBeTruthy();
      expect(screen.getByText('autolab_fetch_proposal_context')).toBeTruthy();
    });
    expect(screen.getAllByText('launch full').length).toBeGreaterThan(0);
    expect(screen.getByText('92% confidence')).toBeTruthy();
    expect(screen.getByText(/document random seed/i)).toBeTruthy();
  });

  it('updates critic and tool-call summaries when an earlier iteration is selected', async () => {
    apiMockState.handlers['/api/v1/experiments/e1/engineer-session'] = {
      session: {
        id: 's1',
        experiment_id: 'e1',
        opencode_version: 'v1.4.11',
        status: 'completed',
        terminal_reason: 'completed:conclusive',
        iteration_count: 2,
        total_tokens_in: 100,
        total_tokens_out: 50,
        total_cost_cents: 123,
        disk_bytes_peak: 4096,
        metadata: {},
        workspace_path: '/tmp/autolab/thread/experiment',
        workspace_git_root: '/tmp/autolab/thread/experiment',
        started_at: '2026-04-29T00:00:00Z',
        ended_at: '2026-04-29T01:00:00Z',
        created_at: '2026-04-29T00:00:00Z',
        updated_at: '2026-04-29T01:00:00Z',
      },
    };
    apiMockState.handlers['/api/v1/engineer-sessions/s1/iterations'] = {
      iterations: [
        engineerIteration('it1', 1, 'revise', 25),
        engineerIteration('it2', 2, 'conclusive', 30),
      ],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it1/critic-reviews'] = {
      reviews: [{
        id: 'cr1',
        iteration_id: 'it1',
        reviewed_git_sha: 'deadbeef',
        review_stage: 'pre_launch',
        verdict: 'revise',
        feedback: { summary: 'Fix the evaluation protocol.' },
        confidence: 0.7,
        flagged_issues: [],
        created_at: '2026-04-29T00:00:00Z',
      }],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it1/tool-calls'] = {
      tool_calls: [{
        id: 'tc1',
        iteration_id: 'it1',
        opencode_message_id: 'm1',
        opencode_part_id: 'p1',
        tool_name: 'bash',
        tool_source: 'builtin',
        status: 'error',
        input_json: {},
        output_truncated: '',
        output_bytes_total: 0,
        error_message: 'pytest failed',
        duration_ms: 125,
        started_at: '2026-04-29T00:00:00Z',
      }],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it2/critic-reviews'] = { reviews: [] };
    apiMockState.handlers['/api/v1/engineer-iterations/it2/tool-calls'] = { tool_calls: [] };
    const { EngineerSessionPanel } = await import('./engineer-session-panel');

    renderWithQuery(<EngineerSessionPanel experimentId="e1" />);
    fireEvent.click(await screen.findByRole('button', { name: /#1/i }));

    await waitFor(() => {
      expect(screen.getByText('Fix the evaluation protocol.')).toBeTruthy();
      expect(screen.getByText('bash')).toBeTruthy();
      expect(screen.getByText('pytest failed')).toBeTruthy();
    });
  });
});

function engineerIteration(id: string, iterationNumber: number, verdict: string, costCents: number) {
  return {
    id,
    session_id: 's1',
    iteration_number: iterationNumber,
    status: iterationNumber === 1 ? 'reviewed' : 'ready_for_review',
    mode: 'build',
    ready_git_sha: iterationNumber === 1 ? 'deadbeef' : 'feedface',
    ready_git_tag: `iter-${iterationNumber}-ready`,
    scratchpad: '',
    critic_verdict: verdict,
    tokens_in: 10,
    tokens_out: 20,
    cost_cents: costCents,
    turn_count: 2,
    tool_call_count: 1,
    metadata: {},
    started_at: '2026-04-29T00:00:00Z',
    ready_at: '2026-04-29T00:10:00Z',
    created_at: '2026-04-29T00:00:00Z',
    updated_at: '2026-04-29T00:10:00Z',
  };
}
