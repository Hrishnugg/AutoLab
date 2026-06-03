import { describe, expect, it } from 'vitest';
import {
  CriticReviewsEnvelopeSchema,
  EngineerIterationsEnvelopeSchema,
  EngineerSessionDetailEnvelopeSchema,
  EngineerSessionEnvelopeSchema,
  EngineerSessionsEnvelopeSchema,
  EngineerToolCallsEnvelopeSchema,
} from './engineer';

describe('engineer schemas', () => {
  it('parses a nullable session envelope', () => {
    expect(EngineerSessionEnvelopeSchema.parse({ session: null }).session).toBeNull();
  });

  it('parses an enriched engineer session envelope', () => {
    const parsed = EngineerSessionEnvelopeSchema.parse({
      session: {
        id: 's1',
        experiment_id: 'e1',
        opencode_version: 'v1.4.11',
        opencode_session_id: 'oc1',
        status: 'running',
        iteration_count: 2,
        total_tokens_in: 100,
        total_tokens_out: 50,
        total_cost_cents: 123,
        disk_bytes_peak: 4096,
        metadata: { created_by: 'test' },
        workspace_path: '/tmp/autolab/thread/experiment',
        workspace_git_root: '/tmp/autolab/thread/experiment',
        started_at: '2026-04-29T00:00:00Z',
        created_at: '2026-04-29T00:00:00Z',
        updated_at: '2026-04-29T00:00:00Z',
      },
    });
    expect(parsed.session?.workspace_path).toBe('/tmp/autolab/thread/experiment');
    expect(parsed.session?.terminal_reason).toBe('');
  });

  it('parses engineer session list and detail envelopes', () => {
    const session = {
      id: 's1',
      experiment_id: 'e1',
      experiment_name: 'attention-routing-v2',
      experiment_status: 'running',
      opencode_version: 'v1.4.11',
      opencode_session_id: 'oc1',
      status: 'running',
      iteration_count: 3,
      total_tokens_in: 32000,
      total_tokens_out: 16000,
      total_cost_cents: 142,
      disk_bytes_peak: 4096,
      metadata: { created_by: 'test' },
      workspace_path: '/tmp/autolab/thread/experiment',
      workspace_git_root: '/tmp/autolab/thread/experiment',
      latest_iteration_id: 'it3',
      latest_iteration_number: 3,
      latest_iteration_status: 'ready_for_review',
      latest_critic_verdict: 'launch_full',
      started_at: '2026-04-29T00:00:00Z',
      created_at: '2026-04-29T00:00:00Z',
      updated_at: '2026-04-29T00:00:00Z',
    };

    expect(EngineerSessionsEnvelopeSchema.parse({ sessions: [session] }).sessions[0].latest_iteration_number).toBe(3);
    expect(EngineerSessionDetailEnvelopeSchema.parse({ session }).session.experiment_name).toBe('attention-routing-v2');
  });

  it('parses iterations, critic reviews, and tool calls', () => {
    expect(EngineerIterationsEnvelopeSchema.parse({
      iterations: [{
        id: 'it1',
        session_id: 's1',
        iteration_number: 1,
        status: 'ready_for_review',
        mode: 'build',
        ready_git_sha: 'deadbeef',
        ready_git_tag: 'iter-1-ready',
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
      }],
    }).iterations[0].critic_verdict).toBe('launch_full');

    expect(CriticReviewsEnvelopeSchema.parse({
      reviews: [{
        id: 'cr1',
        iteration_id: 'it1',
        reviewed_git_sha: 'deadbeef',
        review_stage: 'pre_launch',
        verdict: 'launch_full',
        feedback: { summary: 'Looks sound', next_steps: ['launch'] },
        confidence: 0.91,
        flagged_issues: [{ severity: 'minor', message: 'document seed' }],
        created_at: '2026-04-29T00:00:00Z',
      }],
    }).reviews[0].feedback.summary).toBe('Looks sound');

    expect(EngineerToolCallsEnvelopeSchema.parse({
      tool_calls: [{
        id: 'tc1',
        iteration_id: 'it1',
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
    }).tool_calls[0].tool_source).toBe('mcp_autolab');
  });
});
