import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { fetchApiParsed, postApi } from '@/lib/api-client';
import { formatApiError, formatRelativeTime } from '@/lib/format';
import {
  IssueOperatorTokenResponseSchema,
  OperatorTokenListSchema,
  type IssueOperatorTokenResponse,
  type OperatorToken,
} from '@/lib/schemas/operator-tokens';

// Operator-token admin surface. Issuance returns the raw token once; the
// page pins it in a reveal banner until the operator dismisses it. All
// subsequent views show only the prefix.

async function fetchTokens() {
  return fetchApiParsed('/api/v1/admin/tokens', undefined, OperatorTokenListSchema);
}

async function issueToken(operatorName: string): Promise<IssueOperatorTokenResponse> {
  const raw = await postApi<unknown>('/api/v1/admin/tokens', { operator_name: operatorName });
  const parsed = IssueOperatorTokenResponseSchema.safeParse(raw);
  if (!parsed.success) {
    throw new Error(`Server response shape mismatch: ${parsed.error.message}`);
  }
  return parsed.data;
}

async function revokeToken(id: string): Promise<void> {
  await postApi<void>(`/api/v1/admin/tokens/${id}/revoke`);
}

export function AdminTokensPage() {
  const queryClient = useQueryClient();
  const [newOperatorName, setNewOperatorName] = useState('');
  const [revealedToken, setRevealedToken] = useState<IssueOperatorTokenResponse | null>(null);
  const [copyFeedback, setCopyFeedback] = useState<string | null>(null);

  const { data, isLoading, isError, error } = useQuery({
    queryKey: ['admin-tokens'],
    queryFn: fetchTokens,
  });

  const issueMutation = useMutation({
    mutationFn: (name: string) => issueToken(name),
    onSuccess: (response) => {
      setRevealedToken(response);
      setNewOperatorName('');
      queryClient.invalidateQueries({ queryKey: ['admin-tokens'] });
    },
  });

  const revokeMutation = useMutation({
    mutationFn: (id: string) => revokeToken(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-tokens'] });
    },
  });

  const handleCopy = async (raw: string) => {
    try {
      await navigator.clipboard.writeText(raw);
      setCopyFeedback('Copied');
      window.setTimeout(() => setCopyFeedback(null), 1500);
    } catch {
      setCopyFeedback('Copy failed');
    }
  };

  const items = data?.items ?? [];

  return (
    <div>
      <div className="mb-8">
        <p className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Operator Tokens
        </p>
        <h1 className="font-editorial text-[40px] font-light leading-none text-text-primary">
          Admin access
        </h1>
        <p className="mt-3 max-w-[700px] font-body text-[14px] leading-[1.5] text-text-body">
          Issue per-operator tokens so admin actions attribute to the real human and can be
          revoked without redeploying. The env <code className="font-data text-[12px]">OPERATOR_ADMIN_TOKEN</code>
          {' '}stays as a bootstrap / break-glass fallback — calls authed by it show as <em>env</em>.
        </p>
      </div>

      {revealedToken && (
        <div className="mb-6 rounded-2xl border border-amber/40 bg-amber/10 p-5">
          <p className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-amber">
            New token — copy now
          </p>
          <p className="mb-3 font-body text-[13px] text-text-body">
            This is the only time <strong>{revealedToken.meta.operator_name}</strong>&apos;s token is
            shown. Record it in a password manager or paste it into <code className="font-data text-[12px]">web/.env.local</code>
            {' '}as <code className="font-data text-[12px]">VITE_OPERATOR_TOKEN</code>. Dismiss this banner when done.
          </p>
          <div className="flex items-center gap-3">
            <code className="flex-1 rounded-md bg-white/70 px-3 py-2 font-data text-[13px] text-text-primary">
              {revealedToken.token}
            </code>
            <button
              type="button"
              onClick={() => handleCopy(revealedToken.token)}
              className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70"
            >
              {copyFeedback ?? 'Copy'}
            </button>
            <button
              type="button"
              onClick={() => setRevealedToken(null)}
              className="glass-pill font-body text-sm font-medium text-text-secondary hover:bg-white/70"
            >
              Dismiss
            </button>
          </div>
        </div>
      )}

      <div className="mb-8 glass-panel p-5">
        <p className="mb-3 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Issue new token
        </p>
        <form
          className="flex items-center gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            const name = newOperatorName.trim();
            if (!name) return;
            issueMutation.mutate(name);
          }}
        >
          <input
            type="text"
            value={newOperatorName}
            onChange={(event) => setNewOperatorName(event.target.value)}
            placeholder="Operator name"
            className="flex-1 rounded-md border border-white/60 bg-white/60 px-3 py-2 font-body text-sm text-text-primary placeholder:text-text-muted focus:outline-none focus:ring-2 focus:ring-amber/40"
            disabled={issueMutation.isPending}
            aria-label="Operator name"
          />
          <button
            type="submit"
            disabled={!newOperatorName.trim() || issueMutation.isPending}
            className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 disabled:opacity-40"
          >
            {issueMutation.isPending ? 'Issuing…' : 'Issue'}
          </button>
        </form>
        {issueMutation.isError && (
          <p className="mt-2 font-body text-sm text-coral">
            {formatApiError(issueMutation.error, 'Issue failed')}
          </p>
        )}
      </div>

      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading tokens…</p>
          </div>
        ) : isError ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-coral">{formatApiError(error, 'Failed to load tokens')}</p>
          </div>
        ) : items.length === 0 ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">No tokens issued yet.</p>
          </div>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="w-[180px] px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Operator</th>
                <th className="w-[130px] px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Prefix</th>
                <th className="w-[120px] px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Status</th>
                <th className="w-[150px] px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Created</th>
                <th className="w-[150px] px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Last used</th>
                <th className="w-[100px] px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Action</th>
              </tr>
            </thead>
            <tbody>
              {items.map((token: OperatorToken) => (
                <tr key={token.id} className="border-b border-white/20">
                  <td className="px-4 py-3 font-body text-sm font-medium text-text-primary">{token.operator_name}</td>
                  <td className="px-4 py-3 font-data text-[12px] text-text-secondary">{token.token_prefix}…</td>
                  <td className="px-4 py-3">
                    {token.revoked_at ? (
                      <span className="inline-block rounded-md bg-text-muted/20 px-2.5 py-0.5 font-data text-[11px] font-medium text-text-secondary">
                        revoked
                      </span>
                    ) : (
                      <span className="inline-block rounded-md bg-forest/10 px-2.5 py-0.5 font-data text-[11px] font-medium text-forest">
                        active
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-3 font-body text-xs text-text-muted">{formatRelativeTime(token.created_at)}</td>
                  <td className="px-4 py-3 font-body text-xs text-text-muted">
                    {token.last_used_at ? formatRelativeTime(token.last_used_at) : 'never'}
                  </td>
                  <td className="px-4 py-3 text-right">
                    {!token.revoked_at && (
                      <button
                        type="button"
                        onClick={() => revokeMutation.mutate(token.id)}
                        disabled={revokeMutation.isPending}
                        className="font-body text-xs font-medium text-coral hover:underline disabled:opacity-40"
                      >
                        Revoke
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
