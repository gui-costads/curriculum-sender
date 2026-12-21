import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, input, linkedSignal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ApiService } from '../../api/api.service';
import { ExternalLink } from '../../shared/ui/external-link';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { TailoredView } from '../tailored-view/tailored-view';
import { CoveragePanel } from '../coverage-panel/coverage-panel';

/** One job posting: its tailored resumes, each compared with its source. */
@Component({
  selector: 'app-job-detail',
  imports: [
    CoveragePanel,
    RouterLink,
    DatePipe,
    TailoredView,
    PageHeader,
    ProblemBox,
    ExternalLink,
  ],
  templateUrl: './job-detail.html',
  styleUrl: './job-detail.css',
})
export class JobDetail {
  private readonly api = inject(ApiService);

  /** From the route /vagas/:id (withComponentInputBinding passes it in). */
  readonly id = input.required<string>();

  // params: when id() changes, the resource fetches again by itself.
  protected readonly detail = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getJobPosting(id),
  });

  /** Which tailored resume is shown: 0 = most recent. Back to 0 for another job. */
  protected readonly selected = linkedSignal(() => {
    this.id();
    return 0;
  });

  protected readonly current = computed(() =>
    this.detail.hasValue() ? this.detail.value().tailoredResumes[this.selected()] : undefined,
  );

  // The ResumeVersion the shown tailored resume was made from. While params
  // is undefined (nothing to show yet) the resource stays idle.
  protected readonly original = rxResource({
    params: () => this.current()?.resumeVersion,
    stream: ({ params: version }) => this.api.getResumeVersion(version),
  });

  protected readonly notFound = computed(() => {
    const error = this.detail.error();
    return error instanceof HttpErrorResponse && error.status === 404;
  });
}
