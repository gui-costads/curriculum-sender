import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import {
  Account,
  Additions,
  ApiError,
  ChatAnswer,
  ChatMessage,
  CoverLetter,
  CreateJobRequest,
  CreateJobResponse,
  IgnoredTerms,
  ImportResult,
  JobPosting,
  JobPostingDetail,
  JobPostingList,
  JobQuestions,
  MonthlyUsageList,
  PendingSignIn,
  SecondFactorSetup,
  Resume,
  ResumeVersion,
  SignedIn,
} from './api.models';

/** Also read by the session interceptor, which leaves these requests alone. */
export const SESSION_URL = '/api/session';

/**
 * The only place that knows the API's URLs. Paths are relative ("/api/..."):
 * in development the dev server proxies them to the Go API, so the browser
 * talks to a single origin and the API needs no CORS.
 *
 * Methods return Observables (RxJS): HttpClient's natural type. Components
 * turn them into signals (rxResource), so RxJS stays at this boundary.
 */
@Injectable({ providedIn: 'root' }) // one shared instance, created on first use
export class ApiService {
  // inject() is dependency injection without a constructor parameter.
  private readonly http = inject(HttpClient);

  /** Who is signed in; 401 signed_out when nobody is. */
  getSession(): Observable<string> {
    return this.http.get<{ email: string }>(SESSION_URL).pipe(map((body) => body.email));
  }

  /** The first step: the password. */
  signIn(email: string, password: string): Observable<PendingSignIn> {
    return this.http.post<PendingSignIn>(SESSION_URL, { email, password });
  }

  /** The second step; the session's cookie comes along. */
  enterCode(code: string): Observable<SignedIn> {
    return this.http.post<SignedIn>(`${SESSION_URL}/code`, { code });
  }

  signOut(): Observable<void> {
    return this.http.delete<void>(SESSION_URL);
  }

  /** Whose invitation it is. A POST: the code is a secret, not part of a URL. */
  getInvitedEmail(token: string): Observable<string> {
    return this.http
      .post<{ email: string }>('/api/invitation', { token })
      .pipe(map((body) => body.email));
  }

  /** Creates the account; signing in is a separate step. */
  acceptInvitation(token: string, password: string): Observable<void> {
    return this.http.post<void>('/api/invitation/accept', { token, password });
  }

  /** Whose recovery link it is. */
  getRecoveringEmail(token: string): Observable<string> {
    return this.http
      .post<{ email: string }>('/api/recovery', { token })
      .pipe(map((body) => body.email));
  }

  resetPassword(token: string, password: string): Observable<void> {
    return this.http.post<void>('/api/recovery/accept', { token, password });
  }

  getAccount(): Observable<Account> {
    return this.http.get<Account>('/api/account');
  }

  /** Ends every other session. */
  changePassword(password: string, newPassword: string): Observable<void> {
    return this.http.post<void>('/api/account/password', { password, newPassword });
  }

  /** A new app: the current one works until activateSecondFactor. */
  offerSecondFactor(password: string, code: string): Observable<SecondFactorSetup> {
    return this.http.post<SecondFactorSetup>('/api/account/second-factor', { password, code });
  }

  /** The new app's first code; answers with new recovery codes. */
  activateSecondFactor(code: string): Observable<string[]> {
    return this.http
      .post<{ recoveryCodes: string[] }>('/api/account/second-factor/activation', { code })
      .pipe(map((body) => body.recoveryCodes));
  }

  renewRecoveryCodes(password: string, code: string): Observable<string[]> {
    return this.http
      .post<{ recoveryCodes: string[] }>('/api/account/recovery-codes', { password, code })
      .pipe(map((body) => body.recoveryCodes));
  }

  endOtherSessions(): Observable<void> {
    return this.http.delete<void>('/api/account/sessions');
  }

  /** Erases the account and all its data. It cannot be undone. */
  deleteAccount(password: string, code: string): Observable<void> {
    return this.http.post<void>('/api/account/deletion', { password, code });
  }

  /**
   * Whether Claude can be called (key accepted, model known). Free: the API
   * asks Anthropic about the model and generates nothing. Fails with the
   * same 503 + code as the routes that call Claude.
   */
  checkLlm(): Observable<void> {
    return this.http.get<unknown>('/api/llm/status').pipe(map(() => undefined));
  }

  /** The Claude spend per month (estimates; the bill is in the Console). */
  getMonthlyUsage(): Observable<MonthlyUsageList> {
    return this.http.get<MonthlyUsageList>('/api/usage/monthly');
  }

  /** The job terms the coverage leaves out (company, footer links...). */
  getIgnoredTerms(): Observable<string[]> {
    return this.http
      .get<IgnoredTerms>('/api/coverage/ignored-terms')
      .pipe(map((body) => body.terms));
  }

  /** Replaces the whole list; answers with it as stored (trimmed, sorted). */
  saveIgnoredTerms(terms: readonly string[]): Observable<string[]> {
    return this.http
      .put<IgnoredTerms>('/api/coverage/ignored-terms', { terms })
      .pipe(map((body) => body.terms));
  }

  listJobPostings(): Observable<JobPosting[]> {
    return this.http.get<JobPostingList>('/api/jobs').pipe(map((body) => body.jobPostings));
  }

  getJobPosting(id: string): Observable<JobPostingDetail> {
    // encodeURIComponent: an id taken from the address bar cannot change the path.
    return this.http.get<JobPostingDetail>(`/api/jobs/${encodeURIComponent(id)}`);
  }

  /** The active ResumeVersion; 404 (resume_not_found) before the first save. */
  getResume(): Observable<ResumeVersion> {
    return this.http.get<ResumeVersion>('/api/resume');
  }

  /** Every save creates a new, immutable ResumeVersion. */
  saveResume(resume: Resume): Observable<ResumeVersion> {
    return this.http.put<ResumeVersion>('/api/resume', resume);
  }

  /** Appends confirmed facts to the active version, as a new ResumeVersion. */
  addToResume(additions: Additions): Observable<ResumeVersion> {
    return this.http.post<ResumeVersion>('/api/resume/additions', additions);
  }

  /**
   * Converts PDF/DOCX files into a ResumeDraft; nothing is saved. FormData
   * makes a multipart body; the browser adds the Content-Type with its
   * boundary, so it must not be set by hand.
   */
  importResume(files: readonly File[]): Observable<ImportResult> {
    const body = new FormData();
    for (const file of files) {
      body.append('files', file, file.name);
    }
    return this.http.post<ImportResult>('/api/resume/import', body);
  }

  /**
   * Writes a new cover letter from one tailored resume of the job (Claude,
   * synchronous). The body is empty JSON: the API refuses writes that are
   * not JSON, a lock against cross-site requests.
   */
  writeCoverLetter(postingId: string, tailoredId: string): Observable<CoverLetter> {
    const path = `/api/jobs/${encodeURIComponent(postingId)}/tailored-resumes/${encodeURIComponent(tailoredId)}/cover-letters`;
    return this.http
      .post<{ coverLetter: CoverLetter }>(path, {})
      .pipe(map((body) => body.coverLetter));
  }

  /** Asks about one tailored resume; the last message is the question. */
  askChat(postingId: string, tailoredId: string, messages: ChatMessage[]): Observable<ChatAnswer> {
    const path = `/api/jobs/${encodeURIComponent(postingId)}/tailored-resumes/${encodeURIComponent(tailoredId)}/chat`;
    return this.http.post<ChatAnswer>(path, { messages });
  }

  /** Synchronous on the API side: the answer comes when Claude is done (~1 min). */
  createJob(request: CreateJobRequest): Observable<CreateJobResponse> {
    const guidance = (request.guidance ?? [])
      .map((g) => ({ question: g.question, answer: g.answer.trim() }))
      .filter((g) => g.answer);
    const body: CreateJobRequest = jobBody(request);
    if (guidance.length > 0) {
      body.guidance = guidance;
    }
    return this.http.post<CreateJobResponse>('/api/jobs', body);
  }

  /** What Claude wants to ask before tailoring; each call costs money. */
  askJobQuestions(request: CreateJobRequest): Observable<JobQuestions> {
    return this.http.post<JobQuestions>('/api/jobs/questions', jobBody(request));
  }

  getResumeVersion(version: number): Observable<ResumeVersion> {
    return this.http.get<ResumeVersion>(`/api/resume/versions/${version}`);
  }
}

/** The job itself: the pasted text goes only when there is some. */
function jobBody({ url, description }: CreateJobRequest): CreateJobRequest {
  const text = description?.trim();
  return text ? { url, description: text } : { url };
}

/**
 * The API's error body ({ code?, error, details? }) from a failed request,
 * or a generic message when there is none (API down, proxy error page).
 */
export function apiError(err: unknown): ApiError {
  if (err instanceof HttpErrorResponse && isApiError(err.error)) {
    return err.error;
  }
  return { error: 'A API não respondeu.' };
}

function isApiError(body: unknown): body is ApiError {
  return typeof body === 'object' && body !== null && typeof (body as ApiError).error === 'string';
}
