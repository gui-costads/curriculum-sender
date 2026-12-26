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
import { ChatPanel } from '../chat-panel/chat-panel';
import { AdditionsPanel } from '../additions-panel/additions-panel';
import { jobErrorMessages } from '../job-errors';
import { Additions, ChatMessage, LlmUsage, Suggestion } from '../../api/api.models';
import { describeChat } from '../../shared/usage';

/** Same limit as the API (tailoring.MaxChatMessages). */
const MAX_CHAT_MESSAGES = 20;

const chatMessages: Record<string, string> = {
  chat_failed: 'O Claude não conseguiu responder (resposta recusada ou incompleta). Tente de novo.',
};
import { apiError } from '../../api/api.service';
import { llmErrorMessage } from '../../api/llm-errors';

/** What went wrong: a sentence plus, when there are, the details. */
interface Problem {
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
    AdditionsPanel,
    ChatPanel,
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

  // The chat belongs to the shown tailored resume: another one (or another
  // job) starts a new conversation. Keyed by the id, not the object, so
  // reloading the detail (after a letter) keeps the conversation.
  private readonly currentId = computed(() => this.current()?.id);
  protected readonly chat = linkedSignal<ChatMessage[]>(() => {
    this.currentId();
    return [];
  });
  private readonly chatUsages = linkedSignal<LlmUsage[]>(() => {
    this.currentId();
    return [];
  });
  protected readonly chatProblem = linkedSignal<string | undefined>(() => {
    this.currentId();
    return undefined;
  });
  protected readonly chatWaiting = signal(false);
  protected readonly chatFull = computed(() => this.chat().length >= MAX_CHAT_MESSAGES);
  protected readonly chatSpent = computed(() => describeChat(this.chatUsages()));

  // A question after a failed one replaces it: messages must alternate.
  protected askChat(postingId: string, question: string) {
    const msgs = this.chat();
    const kept = msgs.at(-1)?.role === 'user' ? msgs.slice(0, -1) : msgs;
    this.chat.set([...kept, { role: 'user', text: question }]);
    this.sendChat(postingId);
  }

  protected sendChat(postingId: string) {
    const tailoredId = this.currentId();
    if (!tailoredId || this.chatWaiting()) {
      return;
    }
    this.chatWaiting.set(true);
    this.chatProblem.set(undefined);
    this.api.askChat(postingId, tailoredId, this.chat()).subscribe({
      next: (answer) => {
        this.chatWaiting.set(false);
        if (this.currentId() !== tailoredId) {
          return; // the Owner moved to another tailored resume meanwhile
        }
        this.chat.update((msgs) => [...msgs, { role: 'assistant', text: answer.answer }]);
        // An answer without suggestions keeps the ones still to confirm.
        if (answer.suggestions.length > 0) {
          this.clearAdditions();
          this.suggestions.set(answer.suggestions);
        }
        if (answer.usage) {
          this.chatUsages.update((list) => [...list, answer.usage!]);
        }
      },
      error: (err: unknown) => {
        this.chatWaiting.set(false);
        if (this.currentId() !== tailoredId) {
          return;
        }
        const body = apiError(err);
        this.chatProblem.set(
          (body.code && chatMessages[body.code]) ??
            llmErrorMessage(body.code) ??
            (err instanceof HttpErrorResponse && err.status === 422
              ? 'A conversa ficou longa demais. Comece uma nova conversa.'
              : 'Não consegui perguntar. Confira se a API está rodando.'),
        );
      },
    });
  }

  protected resetChat() {
    this.chat.set([]);
    this.chatUsages.set([]);
    this.chatProblem.set(undefined);
    this.clearAdditions();
  }

  // What the chat suggests adding to the base resume. Like the chat, it
  // belongs to the shown tailored resume.
  protected readonly suggestions = linkedSignal<Suggestion[]>(() => {
    this.currentId();
    return [];
  });
  protected readonly savedVersion = linkedSignal<number | undefined>(() => {
    this.currentId();
    return undefined;
  });
  protected readonly additionsProblem = linkedSignal<Problem | undefined>(() => {
    this.currentId();
    return undefined;
  });
  protected readonly addingFacts = signal(false);
  protected readonly generating = signal(false);

  private clearAdditions() {
    this.suggestions.set([]);
    this.savedVersion.set(undefined);
    this.additionsProblem.set(undefined);
  }

  protected addFacts(additions: Additions) {
    const tailoredId = this.currentId();
    this.addingFacts.set(true);
    this.additionsProblem.set(undefined);
    this.api.addToResume(additions).subscribe({
      next: (version) => {
        this.addingFacts.set(false);
        if (this.currentId() === tailoredId) {
          this.savedVersion.set(version.version);
        }
      },
      error: (err: unknown) => {
        this.addingFacts.set(false);
        const body = apiError(err);
        const refused = err instanceof HttpErrorResponse && err.status === 422;
        this.additionsProblem.set({
          message: refused
            ? 'Não deu para acrescentar: o texto já está no currículo base ou a experiência mudou desde este ajuste. Confira no editor do currículo.'
            : 'Não consegui salvar no currículo base. Confira se a API está rodando.',
          details: refused ? (body.details ?? []) : [],
        });
      },
    });
  }

  // The same job, with the text already used: the link is not read again.
  protected generateAgain(url: string, description: string) {
    const postingId = this.id();
    this.generating.set(true);
    this.additionsProblem.set(undefined);
    this.api.createJob({ url, description }).subscribe({
      next: () => {
        this.generating.set(false);
        if (this.id() === postingId) {
          this.selected.set(0); // the new one is the most recent
          this.detail.reload();
        }
      },
      error: (err: unknown) => {
        this.generating.set(false);
        const body = apiError(err);
        this.additionsProblem.set({
          message:
            (body.code && jobErrorMessages[body.code]) ??
            'Não consegui gerar de novo. Confira se a API está rodando.',
          details: body.details ?? [],
        });
      },
    });
  }

  protected readonly writingLetter = signal(false);
  protected readonly letterProblem = signal<Problem | undefined>(undefined);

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
