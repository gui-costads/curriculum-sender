import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import {
  ApiError,
  CreateJobRequest,
  CreateJobResponse,
  JobPosting,
  JobPostingDetail,
  JobPostingList,
  ResumeVersion,
} from './api.models';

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

  listJobPostings(): Observable<JobPosting[]> {
    return this.http.get<JobPostingList>('/api/jobs').pipe(map((body) => body.jobPostings));
  }

  getJobPosting(id: string): Observable<JobPostingDetail> {
    // encodeURIComponent: an id taken from the address bar cannot change the path.
    return this.http.get<JobPostingDetail>(`/api/jobs/${encodeURIComponent(id)}`);
  }

  /** Synchronous on the API side: the answer comes when Claude is done (~1 min). */
  createJob(request: CreateJobRequest): Observable<CreateJobResponse> {
    const description = request.description?.trim();
    const body: CreateJobRequest = description
      ? { url: request.url, description }
      : { url: request.url };
    return this.http.post<CreateJobResponse>('/api/jobs', body);
  }

  getResumeVersion(version: number): Observable<ResumeVersion> {
    return this.http.get<ResumeVersion>(`/api/resume/versions/${version}`);
  }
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
