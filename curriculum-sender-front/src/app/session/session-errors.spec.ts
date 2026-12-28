import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { sessionErrorMessage } from './session-errors';

const failed = (status: number, code?: string, retryAfter?: string) =>
  new HttpErrorResponse({
    status,
    error: code ? { code, error: 'english' } : null,
    headers: new HttpHeaders(retryAfter ? { 'Retry-After': retryAfter } : {}),
  });

describe('sessionErrorMessage', () => {
  it.each([
    [failed(401, 'credentials_invalid'), 'E-mail ou senha incorretos'],
    [failed(429, 'too_many_attempts', '30'), 'Espere 30 segundos'],
    [failed(429, 'too_many_attempts', '61'), 'Espere 2 minutos'],
    [failed(429, 'too_many_attempts'), 'Espere alguns minutos'],
    [failed(404, 'invitation_invalid'), 'convite'],
    [failed(422, 'password_common'), 'fácil de adivinhar'],
    [failed(503, 'busy'), 'ocupado'],
    [failed(401, 'code_invalid'), 'código'],
    [failed(401, 'sign_in_expired'), 'senha de novo'],
    [failed(404, 'recovery_invalid'), 'Este link'],
    [failed(0), 'A API não respondeu'],
    [failed(500, 'whatever'), 'A API não respondeu'],
  ])('explains it in Portuguese (%#)', (err, text) => {
    expect(sessionErrorMessage(err)).toContain(text);
    expect(sessionErrorMessage(err)).not.toContain('english');
  });
});
