import { Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import {
  FormField,
  applyEach,
  form,
  maxLength,
  required,
  submit,
  validate,
} from '@angular/forms/signals';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ApiError, CreateJobRequest, LlmUsage } from '../../api/api.models';
import { ApiService, apiError } from '../../api/api.service';
import { llmErrorMessage } from '../../api/llm-errors';
import { httpUrl } from '../../shared/safe-url';
import { describeUsage } from '../../shared/usage';
import { jobErrorMessages } from '../job-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';

/** Same limit as the API (tailoring.MaxAnswerLength). */
const MAX_ANSWER = 1000;

/** A question of Claude's and the Owner's answer, blank until written. */
interface AskedQuestion {
  question: string;
  reason: string;
  answer: string;
}

/**
 * Sends a job link (or its pasted text) and waits for the tailored resume.
 * Before that, if the Owner wants, Claude asks what it is unsure about; the
 * answers go along with the job.
 *
 * Signal Forms (stable in Angular 22): the form is a tree of signals built
 * around a plain model signal; [formField] binds an input to a field, and
 * validation rules live in the schema function passed to form().
 */
@Component({
  selector: 'app-new-job',
  imports: [FormField, PageHeader, ProblemBox],
  templateUrl: './new-job.html',
  styleUrl: './new-job.css',
})
export class NewJob {
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);

  private readonly model = signal({
    url: '',
    description: '',
    questions: [] as AskedQuestion[],
  });
  protected readonly jobForm = form(this.model, (job) => {
    required(job.url, { message: 'Informe o link da vaga.' });
    // Same rule as the API (job.ParseURL) and as the links we render.
    validate(job.url, ({ value }) =>
      value() && !httpUrl(value())
        ? { kind: 'httpUrl', message: 'Informe um link http(s) válido.' }
        : undefined,
    );
    applyEach(job.questions, (q) => {
      maxLength(q.answer, MAX_ANSWER, {
        message: `A resposta pode ter até ${MAX_ANSWER} caracteres.`,
      });
    });
  });

  // Checked once when the page opens: a refused key shows before the Owner
  // pastes a job and waits a minute for nothing. A warning, not a lock: a
  // passing "too many requests" must not stop a send.
  private readonly llmStatus = rxResource({ stream: () => this.api.checkLlm() });
  protected readonly llmWarning = computed(() => {
    const err = this.llmStatus.error();
    if (!err) {
      return null;
    }
    return (
      llmErrorMessage(apiError(err).code) ??
      'Não consegui conferir a conexão com o Claude. Veja o log da API antes de enviar.'
    );
  });

  /** The slow request in course; one at a time. */
  protected readonly waiting = signal<'questions' | 'resume' | null>(null);

  // Which job the questions are about: answers given for one job must not
  // go with another, so editing the link or the text hides them.
  private readonly asked = signal<{ job: string; usage?: LlmUsage } | null>(null);
  private readonly jobKey = computed(() => {
    const { url, description } = this.model();
    return JSON.stringify([url.trim(), description.trim()]);
  });
  protected readonly questionsShown = computed(() => this.asked()?.job === this.jobKey());
  protected readonly questionsCost = computed(() => {
    const usage = this.asked()?.usage;
    return usage ? describeUsage(usage) : '';
  });

  protected readonly showDescription = signal(false);
  protected readonly error = signal<{ message: string; details: string[] } | null>(null);

  protected send(event: Event): Promise<void> {
    event.preventDefault(); // stay on the page: the browser must not post the form itself
    return this.run('resume', async () => {
      const request: CreateJobRequest = this.job();
      if (this.questionsShown()) {
        request.guidance = this.model().questions.map(({ question, answer }) => ({
          question,
          answer,
        }));
      }
      const created = await firstValueFrom(this.api.createJob(request));
      await this.router.navigate(['/vagas', created.jobPosting.id]);
    });
  }

  protected ask(): Promise<void> {
    return this.run('questions', async () => {
      const job = this.jobKey();
      const { questions, usage } = await firstValueFrom(this.api.askJobQuestions(this.job()));
      this.model.update((m) => ({
        ...m,
        questions: questions.map((q) => ({ ...q, answer: '' })),
      }));
      this.asked.set({ job, usage });
    });
  }

  private job(): CreateJobRequest {
    const { url, description } = this.model();
    return { url, description };
  }

  /** Runs a request if the form is valid and none is in course. */
  private async run(what: 'questions' | 'resume', request: () => Promise<void>): Promise<void> {
    if (this.waiting()) {
      return; // the API is synchronous and slow; one request at a time
    }
    // submit() marks every field as touched (so errors show) and runs the
    // action only if the form is valid.
    await submit(this.jobForm, async () => {
      this.waiting.set(what);
      this.error.set(null);
      try {
        await request();
      } catch (err) {
        this.showError(apiError(err));
      } finally {
        this.waiting.set(null);
      }
      return undefined;
    });
  }

  private showError(body: ApiError): void {
    if (body.code === 'job_unreadable') {
      this.showDescription.set(true);
    }
    this.error.set({
      message: (body.code && jobErrorMessages[body.code]) ?? body.error,
      details: body.details ?? [],
    });
  }
}
