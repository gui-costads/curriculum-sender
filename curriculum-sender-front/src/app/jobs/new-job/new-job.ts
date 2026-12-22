import { Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ApiError } from '../../api/api.models';
import { ApiService, apiError } from '../../api/api.service';
import { llmErrorMessage, llmErrorMessages } from '../../api/llm-errors';
import { httpUrl } from '../../shared/safe-url';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';

/** What the Owner reads for each API error code. */
const errorMessages: Record<NonNullable<ApiError['code']>, string> = {
  job_unreadable:
    'Não consegui ler a vaga nesse link (o site pode exigir login ou JavaScript). Cole o texto da vaga abaixo e envie de novo.',
  job_invalid: 'O link não é válido.',
  fabrication:
    'O Claude escreveu fatos que não estão no seu currículo, mesmo na segunda tentativa, então nada foi salvo. Tente de novo; se repetir, revise o currículo base.',
  resume_not_found: 'Você ainda não salvou seu currículo base. Salve-o antes de enviar uma vaga.',
  tailor_failed: 'O Claude não conseguiu gerar o currículo. Tente de novo em instantes.',
  // Not sent by POST /api/jobs; listed because the map covers every code.
  chat_failed: 'O Claude não conseguiu responder. Tente de novo em instantes.',
  letter_failed: 'O Claude não conseguiu escrever a carta. Tente de novo em instantes.',
  ...llmErrorMessages,
};

/**
 * Sends a job link (or its pasted text) and waits for the tailored resume.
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

  private readonly model = signal({ url: '', description: '' });
  protected readonly jobForm = form(this.model, (job) => {
    required(job.url, { message: 'Informe o link da vaga.' });
    // Same rule as the API (job.ParseURL) and as the links we render.
    validate(job.url, ({ value }) =>
      value() && !httpUrl(value())
        ? { kind: 'httpUrl', message: 'Informe um link http(s) válido.' }
        : undefined,
    );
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

  protected readonly sending = signal(false);
  protected readonly showDescription = signal(false);
  protected readonly error = signal<{ message: string; details: string[] } | null>(null);

  protected async send(event: Event): Promise<void> {
    event.preventDefault(); // stay on the page: the browser must not post the form itself
    if (this.sending()) {
      return; // the API is synchronous and slow; one request at a time
    }
    // submit() marks every field as touched (so errors show) and runs the
    // action only if the form is valid.
    await submit(this.jobForm, async () => {
      this.sending.set(true);
      this.error.set(null);
      try {
        const created = await firstValueFrom(this.api.createJob(this.model()));
        await this.router.navigate(['/vagas', created.jobPosting.id]);
      } catch (err) {
        this.showError(apiError(err));
      } finally {
        this.sending.set(false);
      }
      return undefined;
    });
  }

  private showError(body: ApiError): void {
    if (body.code === 'job_unreadable') {
      this.showDescription.set(true);
    }
    this.error.set({
      message: body.code ? errorMessages[body.code] : body.error,
      details: body.details ?? [],
    });
  }
}
