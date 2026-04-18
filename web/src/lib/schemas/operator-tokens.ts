import { z } from 'zod';

// Mirrors internal/research/operator_tokens.go OperatorToken and the
// response envelope from handlers_admin_tokens.go. The raw token is
// returned only from POST /admin/tokens (issue) and never again.

export const OperatorTokenSchema = z.object({
  id: z.string(),
  operator_name: z.string(),
  token_prefix: z.string(),
  created_at: z.string(),
  revoked_at: z.string().nullable().optional(),
  last_used_at: z.string().nullable().optional(),
});

export const OperatorTokenListSchema = z.object({
  items: z.array(OperatorTokenSchema),
});

export const IssueOperatorTokenResponseSchema = z.object({
  token: z.string(),
  meta: OperatorTokenSchema,
});

export type OperatorToken = z.infer<typeof OperatorTokenSchema>;
export type IssueOperatorTokenResponse = z.infer<typeof IssueOperatorTokenResponseSchema>;
