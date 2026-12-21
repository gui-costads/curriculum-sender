import { DatePipe } from '@angular/common';
import { Component, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ApiService } from '../../api/api.service';
import { ExternalLink } from '../../shared/ui/external-link';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';

/** The history: every job posting sent, most recent first. */
@Component({
  selector: 'app-job-list',
  imports: [RouterLink, DatePipe, PageHeader, ProblemBox, ExternalLink],
  templateUrl: './job-list.html',
  styleUrl: './job-list.css',
})
export class JobList {
  private readonly api = inject(ApiService);

  // rxResource turns the Observable into signals: isLoading(), error() and
  // value() update by themselves, and the template re-renders when they change.
  protected readonly postings = rxResource({ stream: () => this.api.listJobPostings() });
}
