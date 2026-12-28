import { HttpErrorResponse } from '@angular/common/http';
import { ApiErrorCode, SessionErrorCode } from '../api/api.models';
import { apiError } from '../api/api.service';

const messages: Partial<Record<ApiErrorCode | SessionErrorCode, string>> = {
  credentials_invalid: 'E-mail ou senha incorretos.',
  busy: 'O servidor está ocupado agora. Espere alguns segundos e tente de novo.',
  invitation_invalid:
    'Este convite não vale mais: já foi usado, venceu ou foi trocado por um mais novo. Peça outro a quem convidou você.',
  password_short: 'A senha precisa ter pelo menos 12 caracteres.',
  password_long: 'A senha pode ter até 128 caracteres.',
  password_common:
    'Essa senha é fácil de adivinhar. Tente uma frase com algumas palavras sem relação entre si.',
};

/** What to tell someone signing in or accepting an invitation. */
export function sessionErrorMessage(err: unknown): string {
  const code = apiError(err).code;
  if (code === 'too_many_attempts') {
    const header = err instanceof HttpErrorResponse ? err.headers.get('Retry-After') : null;
    return `Muitas tentativas seguidas. Espere ${describeWait(Number(header))} e tente de novo.`;
  }
  return (code && messages[code]) ?? 'A API não respondeu como esperado. Tente de novo.';
}

function describeWait(seconds: number): string {
  if (!(seconds > 0)) {
    return 'alguns minutos'; // no header, or not a number
  }
  return seconds <= 60 ? `${seconds} segundos` : `${Math.ceil(seconds / 60)} minutos`;
}
