/** Codes any route that calls Claude can send: it is unavailable, or the person's own limit. */
export type LlmErrorCode =
  | 'spending_limit_reached'
  | 'llm_call_in_progress'
  | 'llm_price_unknown'
  | 'llm_no_credit'
  | 'llm_auth'
  | 'llm_model_unknown'
  | 'llm_rate_limited'
  | 'llm_unavailable';

/**
 * What the Owner reads, and has to do, for each one. Shared by every screen
 * that calls Claude (new job, resume import): one place to reword them.
 */
export const llmErrorMessages: Record<LlmErrorCode, string> = {
  spending_limit_reached:
    'Você usou todo o seu limite deste mês com o Claude. Ele volta no dia 1º; se precisar antes, peça a quem cuida desta instalação para aumentar. O que já está salvo continua disponível.',
  llm_call_in_progress:
    'Você já tem um pedido ao Claude em andamento, talvez em outra aba. Espere ele terminar e tente de novo.',
  llm_price_unknown:
    'O modelo configurado não tem preço conhecido, então o limite de gasto não poderia ser respeitado e o Claude não foi chamado. Quem cuida desta instalação precisa escolher outro ANTHROPIC_MODEL.',
  llm_no_credit:
    'Sua conta da API da Anthropic está sem créditos ou atingiu o limite de gasto. Compre créditos (ou ajuste o limite) em console.anthropic.com, em Plans & Billing, e tente de novo. Nada foi salvo.',
  llm_auth:
    'A chave da Anthropic está ausente ou foi recusada (inválida, revogada ou sem permissão). Confira a ANTHROPIC_API_KEY no .env (ou rode `ant auth login`) e reinicie a API.',
  llm_model_unknown:
    'O modelo configurado não existe na API da Anthropic (erro de digitação ou modelo aposentado). Confira o ANTHROPIC_MODEL no .env (ex.: claude-opus-5-5 ou claude-haiku-5-5) e reinicie a API.',
  llm_rate_limited:
    'A API da Anthropic recebeu pedidos demais em pouco tempo. Espere um minuto e tente de novo.',
  llm_unavailable:
    'A API da Anthropic está sobrecarregada ou fora do ar (ou sem internet aqui). Tente de novo em alguns minutos.',
};

/** The message for an LLM error code, or undefined for any other code. */
export function llmErrorMessage(code: string | undefined): string | undefined {
  return code && code in llmErrorMessages ? llmErrorMessages[code as LlmErrorCode] : undefined;
}
