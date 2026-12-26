import { HttpInterceptorFn, HttpRequest } from '@angular/common/http';
import { inject } from '@angular/core';
import { last, retry, switchMap, throwError } from 'rxjs';
import { SESSION_URL, apiError } from '../api/api.service';
import { Session } from './session';

/**
 * Runs around every request. When the API answers that there is no session,
 * the request waits for the person to sign in again and then goes once more,
 * so the page that sent it notices nothing. Repeating is safe: the API
 * refuses before doing anything.
 */
export const sessionInterceptor: HttpInterceptorFn = (req, next) => {
  if (req.url === SESSION_URL) {
    return next(req); // signing in, or asking whether there is a session
  }
  const session = inject(Session);
  // The API refuses without reading the body, and a browser still uploading
  // files may then see a broken connection instead of the answer: ask first.
  const sent =
    req.body instanceof FormData
      ? next(new HttpRequest('GET', SESSION_URL)).pipe(
          last(),
          switchMap(() => next(req)),
        )
      : next(req);
  return sent.pipe(
    // retry sends again when `delay` emits, and fails when it fails.
    retry({
      delay: (err: unknown) =>
        apiError(err).code === 'signed_out' ? session.waitForSignIn() : throwError(() => err),
    }),
  );
};
