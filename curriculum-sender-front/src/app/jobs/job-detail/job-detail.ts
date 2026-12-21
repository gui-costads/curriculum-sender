import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, input, linkedSignal, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ApiService } from '../../api/api.service';
import { ExternalLink } from '../../shared/ui/external-link';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { TailoredView } from '../tailored-view/tailored-view';
import { CoveragePanel } from '../coverage-panel/coverage-panel';
import { describeUsage } from '../../shared/usage';
import { CoverLetterPanel } from '../cover-letter-panel/cover-letter-panel';
import { apiError } from '../../api/api.service';
import { llmErrorMessage } from '../../api/llm-errors';

/** What went wrong writing a letter: a sentence plus, for fabrication, the violations. */
interface LetterProblem {
  message: string;
  details: string[];
}

const letterMessages: Record<string, string> = {
  fabrication:
    'A carta tinha fatos que não estão no seu currículo, mesmo depois de uma nova tentativa. Nada foi salvo; tente de novo.',
  letter_failed:
    'O Claude não conseguiu escrever a carta (resposta recusada ou incompleta). Nada foi salvo; tente de novo.',
};

/** One job posting: its tailored resumes, each compared with its source. */
@Component({
  selector: 'app-job-detail',
  imports: [
    CoverLetterPanel,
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
  protected readonly describeUsage = describeUsage;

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

  // The terms the coverage leaves out: one list for every job.
  protected readonly ignored = rxResource({ stream: () => this.api.getIgnoredTerms() });
  protected readonly ignoredTerms = computed(() =>
    this.ignored.hasValue() ? this.ignored.value() : [],
  );
  protected readonly ignoreError = signal(false);

  protected ignoreTerm(term: string) {
    this.saveIgnored([...this.ignoredTerms(), term]);
  }

  protected restoreTerm(term: string) {
    const key = term.toLowerCase();
    this.saveIgnored(this.ignoredTerms().filter((t) => t.toLowerCase() !== key));
  }

  // The API filters the coverage, so after saving the detail is fetched
  // again. reload() keeps the current value on screen meanwhile (status
  // 'reloading', not 'loading'), so the page does not blank out.
  private saveIgnored(terms: string[]) {
    this.ignoreError.set(false);
    this.api.saveIgnoredTerms(terms).subscribe({
      next: (saved) => {
        this.ignored.set(saved);
        this.detail.reload();
      },
      error: () => this.ignoreError.set(true),
    });
  }

  protected readonly writingLetter = signal(false);
  protected readonly letterProblem = signal<LetterProblem | undefined>(undefined);

  // The letter is saved by the API and comes back with the detail, so after
  // writing it the detail is reloaded (status 'reloading': no blank page).
  protected writeLetter(postingId: string, tailoredId: string) {
    this.writingLetter.set(true);
    this.letterProblem.set(undefined);
    this.api.writeCoverLetter(postingId, tailoredId).subscribe({
      next: () => {
        this.writingLetter.set(false);
        this.detail.reload();
      },
      error: (err: unknown) => {
        this.writingLetter.set(false);
        const body = apiError(err);
        const message =
          (body.code && letterMessages[body.code]) ??
          llmErrorMessage(body.code) ??
          'Não consegui escrever a carta. Confira se a API está rodando.';
        this.letterProblem.set({
          message,
          details: body.code === 'fabrication' ? (body.details ?? []) : [],
        });
      },
    });
  }

  protected readonly notFound = computed(() => {
    const error = this.detail.error();
    return error instanceof HttpErrorResponse && error.status === 404;
  });
}
