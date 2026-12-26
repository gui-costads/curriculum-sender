import { ApiErrorCode, SessionErrorCode } from '../api/api.models';
import { llmErrorMessages } from '../api/llm-errors';

/** What the Owner reads for each API error code. */
export const jobErrorMessages: Record<ApiErrorCode, string> &
  Partial<Record<SessionErrorCode, string>> = {
  job_unreadable:
    'Não consegui ler a vaga nesse link (o site pode exigir login ou JavaScript). Cole o texto da vaga abaixo e envie de novo.',
  job_invalid: 'O link não é válido.',
  fabrication:
    'O Claude escreveu fatos que não estão no seu currículo, mesmo na segunda tentativa, então nada foi salvo. Tente de novo; se repetir, revise o currículo base.',
  resume_not_found: 'Você ainda não salvou seu currículo base. Salve-o antes de enviar uma vaga.',
  tailor_failed: 'O Claude não conseguiu gerar o currículo. Tente de novo em instantes.',
  questions_failed:
    'O Claude não conseguiu preparar as perguntas. Tente de novo ou gere o currículo direto.',
  // Not sent by a generation; listed because the map covers every code
  // but the session's, which never reach a page (see session-interceptor).
  chat_failed: 'O Claude não conseguiu responder. Tente de novo em instantes.',
  letter_failed: 'O Claude não conseguiu escrever a carta. Tente de novo em instantes.',
  ...llmErrorMessages,
};
