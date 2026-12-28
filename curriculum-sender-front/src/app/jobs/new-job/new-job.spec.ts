import { HttpErrorResponse } from '@angular/common/http';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Observable, Subject, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { ApiError, CreateJobRequest, CreateJobResponse, JobQuestions } from '../../api/api.models';
import { NewJob } from './new-job';

@Component({ template: '' })
class Blank {}

class FakeApi {
  requests: CreateJobRequest[] = [];
  answer: Observable<CreateJobResponse> = of({ jobPosting: { id: 'a1' } } as CreateJobResponse);

  questionRequests: CreateJobRequest[] = [];
  questions: Observable<JobQuestions> = of({
    questions: [
      { question: 'O que destacar?', reason: 'A vaga pede APIs.' },
      { question: 'Algo a omitir?', reason: 'O currículo é longo.' },
    ],
  });

  askJobQuestions(request: CreateJobRequest) {
    this.questionRequests.push(request);
    return this.questions;
  }

  llm: Observable<void> = of(undefined);

  checkLlm() {
    return this.llm;
  }

  createJob(request: CreateJobRequest) {
    this.requests.push(request);
    return this.answer;
  }
}

const failWith = (status: number, body: ApiError) =>
  throwError(() => new HttpErrorResponse({ status, error: body }));

async function render(api: FakeApi) {
  TestBed.configureTestingModule({
    imports: [NewJob],
    providers: [
      provideRouter([{ path: 'vagas/:id', component: Blank }]),
      { provide: ApiService, useValue: api },
    ],
  });
  const fixture = TestBed.createComponent(NewJob);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;

  const type = async (selector: string, value: string) => {
    const field = page.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!;
    field.value = value;
    field.dispatchEvent(new Event('input'));
    await fixture.whenStable();
  };
  const send = async () => {
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
  };
  const ask = async () => {
    page.querySelector<HTMLButtonElement>('button.ask')!.click();
    await fixture.whenStable();
  };
  return { fixture, page, type, send, ask };
}

describe('NewJob', () => {
  describe('questions before generating', () => {
    it('shows what Claude asks and sends the answers', async () => {
      const api = new FakeApi();
      const { page, type, send, ask } = await render(api);
      await type('#url', 'https://jobs.example.com/1');

      await ask();
      expect(api.questionRequests).toEqual([
        { url: 'https://jobs.example.com/1', description: '' },
      ]);
      const section = page.querySelector('.questions')!;
      expect(section.textContent).toContain('O que destacar?');
      expect(section.textContent).toContain('A vaga pede APIs.');
      expect(section.textContent).toContain('currículo base'); // answers add no facts
      expect(page.querySelector('button.ask')).toBeNull(); // asking again costs again
      expect(api.requests).toEqual([]);

      await type('#answer-0', 'As APIs de cobrança');
      await send();
      expect(api.requests[0].guidance?.[0]).toEqual({
        question: 'O que destacar?',
        answer: 'As APIs de cobrança',
      });
    });

    it('does not send answers given for another job', async () => {
      const api = new FakeApi();
      const { page, type, send, ask } = await render(api);
      await type('#url', 'https://jobs.example.com/1');
      await ask();
      await type('#answer-0', 'APIs');

      await type('#url', 'https://jobs.example.com/2');
      expect(page.querySelector('.questions')).toBeNull();
      expect(page.querySelector('button.ask')).not.toBeNull();
      await send();
      expect(api.requests[0].guidance).toBeUndefined();
    });

    it('says when Claude has no doubts', async () => {
      const api = new FakeApi();
      api.questions = of({ questions: [] });
      const { page, type, ask } = await render(api);
      await type('#url', 'https://jobs.example.com/1');
      await ask();

      expect(page.querySelector('.questions')?.textContent).toContain('não tem dúvidas');
    });

    it('checks the link first and explains a failure', async () => {
      const api = new FakeApi();
      const { page, type, ask } = await render(api);
      await ask();
      expect(page.querySelector('#url-error')?.textContent).toContain('Informe o link');
      expect(api.questionRequests).toEqual([]);

      api.questions = failWith(502, { code: 'questions_failed', error: 'x' });
      await type('#url', 'https://jobs.example.com/1');
      await ask();
      expect(page.querySelector('[role="alert"]')?.textContent).toContain('preparar as perguntas');

      api.questions = failWith(422, { code: 'job_unreadable', error: 'x' });
      await ask();
      expect(page.querySelector('#description')).not.toBeNull();
    });

    it('locks both buttons while it waits', async () => {
      const api = new FakeApi();
      api.questions = new Subject<JobQuestions>();
      const { page, type, send, ask } = await render(api);
      await type('#url', 'https://jobs.example.com/1');
      await ask();

      expect(page.querySelector('.working')?.textContent).toContain('dúvidas');
      expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true);
      await send();
      expect(api.requests).toEqual([]);
    });
  });

  // Checked when the page opens, so a refused key shows before the Owner
  // pastes a job and waits a minute for nothing.
  it('warns at once when Claude cannot be called, but still lets the Owner send', async () => {
    const api = new FakeApi();
    api.llm = failWith(503, { code: 'llm_auth', error: 'the LLM service rejected the API key' });
    const { page } = await render(api);

    expect(page.querySelector('.llm-warning')?.textContent).toContain('ausente ou foi recusada');
    expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false);
  });

  it('warns when the configured model does not exist', async () => {
    const api = new FakeApi();
    api.llm = failWith(503, {
      code: 'llm_model_unknown',
      error: 'the configured LLM model does not exist',
    });
    const { page } = await render(api);

    expect(page.querySelector('.llm-warning')?.textContent).toContain('ANTHROPIC_MODEL');
  });

  it('says it could not check when the error is not a known Claude one', async () => {
    const api = new FakeApi();
    api.llm = failWith(500, { error: 'internal error' });
    const { page } = await render(api);

    expect(page.querySelector('.llm-warning')?.textContent).toContain('Não consegui conferir');
  });

  it('shows no warning when Claude answers', async () => {
    const { page } = await render(new FakeApi());

    expect(page.querySelector('.llm-warning')).toBeNull();
  });

  it('sends the link and opens the new job posting', async () => {
    const api = new FakeApi();
    const { type, send } = await render(api);

    await type('#url', 'https://jobs.example.com/1');
    await send();

    expect(api.requests).toEqual([{ url: 'https://jobs.example.com/1', description: '' }]);
    expect(TestBed.inject(Router).url).toBe('/vagas/a1');
  });

  it('checks the link before calling the API', async () => {
    const api = new FakeApi();
    const { page, type, send } = await render(api);

    await send();
    expect(page.querySelector('#url-error')?.textContent).toContain('Informe o link da vaga');

    await type('#url', 'javascript:alert(1)');
    await send();
    expect(page.querySelector('#url-error')?.textContent).toContain('link http(s) válido');

    expect(api.requests).toEqual([]);
  });

  it('shows that it is working while Claude generates, and does not send twice', async () => {
    const api = new FakeApi();
    const pending = new Subject<CreateJobResponse>();
    api.answer = pending;
    const { fixture, page, type, send } = await render(api);

    await type('#url', 'https://jobs.example.com/1');
    await send();
    expect(page.querySelector('[role="status"]')?.textContent).toContain('pode levar');
    expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true);

    await send();
    expect(api.requests).toHaveLength(1);

    pending.next({ jobPosting: { id: 'a1' } } as CreateJobResponse);
    pending.complete();
    await new Promise((resolve) => setTimeout(resolve)); // let the awaited answer resume the action
    await fixture.whenStable(); // then wait for the navigation it starts
    expect(TestBed.inject(Router).url).toBe('/vagas/a1');
  });

  it('asks for the pasted text when the link could not be read', async () => {
    const api = new FakeApi();
    api.answer = failWith(422, {
      code: 'job_unreadable',
      error: 'could not read',
      details: ['job: the site answered 403'],
    });
    const { page, type, send } = await render(api);
    expect(page.querySelector('textarea')).toBeNull();

    await type('#url', 'https://jobs.example.com/1');
    await send();

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('Não consegui ler a vaga');
    expect(page.querySelector('[role="alert"]')?.textContent).toContain('the site answered 403');
    expect(page.querySelector('textarea')).not.toBeNull();
    expect(page.querySelector<HTMLInputElement>('#url')!.value).toBe('https://jobs.example.com/1');

    api.answer = of({ jobPosting: { id: 'a1' } } as CreateJobResponse);
    await type('textarea', 'Vaga para pessoa desenvolvedora Go.');
    await send();
    expect(api.requests[1]).toEqual({
      url: 'https://jobs.example.com/1',
      description: 'Vaga para pessoa desenvolvedora Go.',
    });
  });

  it('lets the Owner paste the text without trying the link first', async () => {
    const { page, fixture } = await render(new FakeApi());

    page.querySelector<HTMLButtonElement>('button.paste')!.click();
    await fixture.whenStable();

    expect(page.querySelector('textarea')).not.toBeNull();
  });

  it.each<[string, number, ApiError, string]>([
    [
      'fabrication',
      422,
      { code: 'fabrication', error: 'x', details: ['skills[1]: skill not in resume: "Rust"'] },
      'fatos que não estão no seu currículo',
    ],
    [
      'no resume yet',
      404,
      { code: 'resume_not_found', error: 'x' },
      'ainda não salvou seu currículo',
    ],
    [
      'invalid job',
      422,
      { code: 'job_invalid', error: 'x', details: ['job URL must be http(s)'] },
      'link não é válido',
    ],
    ['Claude failed', 502, { code: 'tailor_failed', error: 'x' }, 'não conseguiu gerar'],
    ['limit reached', 429, { code: 'spending_limit_reached', error: 'x' }, 'limite deste mês'],
    ['another call', 409, { code: 'llm_call_in_progress', error: 'x' }, 'em andamento'],
    ['no price', 503, { code: 'llm_price_unknown', error: 'x' }, 'preço conhecido'],
    ['no credit', 503, { code: 'llm_no_credit', error: 'x' }, 'créditos'],
    ['key rejected', 503, { code: 'llm_auth', error: 'x' }, 'ANTHROPIC_API_KEY'],
    ['model unknown', 503, { code: 'llm_model_unknown', error: 'x' }, 'ANTHROPIC_MODEL'],
    ['rate limited', 503, { code: 'llm_rate_limited', error: 'x' }, 'Espere'],
    ['Claude down', 503, { code: 'llm_unavailable', error: 'x' }, 'fora do ar'],
    ['unknown', 500, { error: 'internal error' }, 'internal error'],
  ])('explains the error: %s', async (_, status, body, text) => {
    const api = new FakeApi();
    api.answer = failWith(status, body);
    const { page, type, send } = await render(api);

    await type('#url', 'https://jobs.example.com/1');
    await send();

    const alert = page.querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain(text);
    for (const detail of body.details ?? []) {
      expect(alert.textContent).toContain(detail);
    }
    expect(TestBed.inject(Router).url).toBe('/');
  });
});
