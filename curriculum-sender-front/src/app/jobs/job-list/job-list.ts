import { DatePipe } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ApiService } from '../../api/api.service';
import { ExternalLink } from '../../shared/ui/external-link';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { describeBudget, describeMonth } from '../../shared/usage';
import { searchPostings } from '../search';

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

  // Its own resource: if the spend cannot be read, the list still shows.
  private readonly usage = rxResource({ stream: () => this.api.getMonthlyUsage() });
  /** One line per month, most recent first; [] when nothing was spent or on error. */
  protected readonly spend = computed(() =>
    this.usage.error() ? [] : (this.usage.value()?.months ?? []).map(describeMonth),
  );
  /** This month against the person's limit; null while unknown. */
  protected readonly budget = computed(() => {
    const usage = this.usage.error() ? undefined : this.usage.value();
    return usage
      ? { text: describeBudget(usage), reached: usage.spentMicroUsd >= usage.limitMicroUsd }
      : null;
  });

  // A single text field: a plain signal is enough (no form needed).
  protected readonly query = signal('');
  protected readonly found = computed(() =>
    searchPostings(this.postings.value() ?? [], this.query()),
  );

  protected onSearch(event: Event) {
    this.query.set((event.target as HTMLInputElement).value);
  }
}
