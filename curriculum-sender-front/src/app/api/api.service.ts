import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { JobPosting, JobPostingDetail, JobPostingList, ResumeVersion } from './api.models';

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

  getResumeVersion(version: number): Observable<ResumeVersion> {
    return this.http.get<ResumeVersion>(`/api/resume/versions/${version}`);
  }
}
