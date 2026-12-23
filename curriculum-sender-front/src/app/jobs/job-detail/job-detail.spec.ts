import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Observable, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import {
  Additions,
  ChatAnswer,
  ChatMessage,
  CoverLetter,
  CreateJobRequest,
  JobPostingDetail,
  Resume,
  ResumeVersion,
  TailoredContent,
} from '../../api/api.models';
import { JobDetail } from './job-detail';

const contact = { email: '', phone: '', location: '', links: [] };
const base = (summary: string): Resume => ({
  name: 'Ada',
  headline: '',
  summary,
  contact,
  skills: [],
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: [`original of ${summary}`],
    },
  ],
  projects: [],
  education: [],
  certifications: [],
  languages: [],
});
const tailoredFrom = (summary: string): TailoredContent => ({
  ...base(summary),
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: [{ text: `rewritten ${summary}`, source: 0 }],
    },
  ],
  projects: [],
});

const detail: JobPostingDetail = {
  jobPosting: {
    id: 'a1',
    url: 'https://jobs.example.com/1',
    title: 'Backend Go',
    company: 'Acme',
    createdAt: '2026-12-10T14:00:00Z',
  },
  tailoredResumes: [
    {
      id: 't2',
      resumeVersion: 2,
      jobDescription: 'We need Go.',
      createdAt: '2026-12-11T10:00:00Z',
      resume: tailoredFrom('newest'),
      coverage: { used: ['Go'], unused: [], missing: ['AWS'], unsure: [] },
      usage: {
        model: 'claude-haiku-5-5',
        inputTokens: 9000,
        outputTokens: 3000,
        costMicroUsd: 2400,
      },
    },
    {
      id: 't1',
      resumeVersion: 1,
      jobDescription: 'Old text.',
      createdAt: '2026-12-10T14:00:00Z',
      resume: tailoredFrom('oldest'),
    },
  ],
};

class FakeApi {
  posting: Observable<JobPostingDetail> = of(detail);
  versionFails = false;
  requestedIds: string[] = [];
  requestedVersions: number[] = [];

  ignored: string[] = ['Linkedin'];
  savedIgnored: string[][] = [];

  getIgnoredTerms() {
    return of(this.ignored);
  }
  saveIgnoredTerms(terms: string[]) {
    this.savedIgnored.push(terms);
    this.ignored = [...terms].sort();
    return of(this.ignored);
  }

  letterResult: Observable<CoverLetter> = of({
    id: 'c1',
    createdAt: '2026-12-21T18:00:00Z',
    paragraphs: [{ text: 'Olá, equipe da Acme.', sources: [] }],
  });
  letterRequests: [string, string][] = [];

  chatAnswers: Observable<ChatAnswer>[] = [];
  chatRequests: { ids: [string, string]; messages: ChatMessage[] }[] = [];

  askChat(postingId: string, tailoredId: string, messages: ChatMessage[]) {
    this.chatRequests.push({ ids: [postingId, tailoredId], messages: [...messages] });
    return this.chatAnswers.shift() ?? of({ answer: 'Resposta.', suggestions: [] });
  }

  writeCoverLetter(postingId: string, tailoredId: string) {
    this.letterRequests.push([postingId, tailoredId]);
    return this.letterResult;
  }

  added: Additions[] = [];
  addResult: Observable<ResumeVersion> = of({ version: 3, createdAt: '', resume: base('newest') });
  addToResume(additions: Additions) {
    this.added.push(additions);
    return this.addResult;
  }

  created: CreateJobRequest[] = [];
  createResult: Observable<unknown> = of({});
  createJob(request: CreateJobRequest) {
    this.created.push(request);
    return this.createResult;
  }

  getJobPosting(id: string) {
    this.requestedIds.push(id);
    return this.posting;
  }

  getResumeVersion(n: number): Observable<ResumeVersion> {
    this.requestedVersions.push(n);
    if (this.versionFails) {
      return throwError(() => new HttpErrorResponse({ status: 500 }));
    }
    return of({ version: n, createdAt: '', resume: base(n === 2 ? 'newest' : 'oldest') });
  }
}

async function render(api: FakeApi) {
  TestBed.configureTestingModule({
    imports: [JobDetail],
    providers: [provideRouter([]), { provide: ApiService, useValue: api }],
  });
  const fixture = TestBed.createComponent(JobDetail);
  fixture.componentRef.setInput('id', 'a1'); // the router does this from /vagas/:id
  await fixture.whenStable();
  return { fixture, page: fixture.nativeElement as HTMLElement };
}

describe('JobDetail', () => {
  it('shows the job posting and its current tailored resume next to the original', async () => {
    const api = new FakeApi();
    const { page } = await render(api);

    expect(api.requestedIds).toEqual(['a1']);
    expect(page.querySelector('h2')?.textContent).toContain('Backend Go');
    expect(page.textContent).toContain('Acme');
    const external = page.querySelector<HTMLAnchorElement>('a.external')!;
    expect(external.getAttribute('href')).toBe('https://jobs.example.com/1');
    expect(external.getAttribute('rel')).toBe('noopener noreferrer');

    // The most recent tailored resume is the current one, compared with the
    // version it was made from.
    expect(api.requestedVersions).toEqual([2]);
    expect(page.querySelector('.rewritten')?.textContent).toContain('rewritten newest');
    expect(page.querySelector('.original')?.textContent).toContain('original of newest');
    expect(page.querySelector('details.job-text')?.textContent).toContain('We need Go.');
  });

  it('shows the coverage of the job terms for the current tailored resume', async () => {
    const { page } = await render(new FakeApi());

    expect(page.querySelector('app-coverage-panel .missing')?.textContent).toContain('AWS');
  });

  it('ignores a term: saves the new list and reloads the coverage, without blanking the page', async () => {
    const api = new FakeApi();
    const { fixture, page } = await render(api);

    page.querySelector<HTMLButtonElement>('button[aria-label="Ignorar AWS"]')!.click();
    fixture.detectChanges();
    expect(page.querySelector('.working')).toBeNull(); // no "Carregando…" flash
    await fixture.whenStable();

    expect(api.savedIgnored).toEqual([['Linkedin', 'AWS']]);
    expect(api.requestedIds).toEqual(['a1', 'a1']); // coverage comes from the API
  });

  it('brings an ignored term back', async () => {
    const api = new FakeApi();
    const { fixture, page } = await render(api);

    page
      .querySelector<HTMLButtonElement>('button[aria-label="Voltar a mostrar Linkedin"]')!
      .click();
    await fixture.whenStable();

    expect(api.savedIgnored).toEqual([[]]);
  });

  it('writes a cover letter for the shown tailored resume and reloads the detail', async () => {
    const api = new FakeApi();
    const { fixture, page } = await render(api);

    page.querySelector<HTMLButtonElement>('app-cover-letter-panel button.write')!.click();
    await fixture.whenStable();

    expect(api.letterRequests).toEqual([['a1', 't2']]);
    expect(api.requestedIds).toEqual(['a1', 'a1']); // the letter comes back with the detail
  });

  it('shows the latest cover letter that came with the tailored resume', async () => {
    const api = new FakeApi();
    api.posting = of({
      ...detail,
      tailoredResumes: [
        {
          ...detail.tailoredResumes[0],
          coverLetter: {
            id: 'c1',
            createdAt: '',
            paragraphs: [{ text: 'Prezada equipe.', sources: [] }],
          },
        },
        detail.tailoredResumes[1],
      ],
    });
    const { page } = await render(api);

    expect(page.querySelector('app-cover-letter-panel .letter')?.textContent).toContain(
      'Prezada equipe.',
    );
  });

  it.each([
    [
      {
        code: 'fabrication',
        error: 'x',
        details: ['paragraphs[1]: number "40%" is not in its sources'],
      },
      'fatos que não estão no seu currículo',
      'paragraphs[1]',
    ],
    [{ code: 'letter_failed', error: 'x' }, 'Claude não conseguiu escrever a carta', ''],
    [{ code: 'llm_no_credit', error: 'x' }, 'sem créditos', ''],
  ])('explains why the letter was not written (%o)', async (body, message, detailText) => {
    const api = new FakeApi();
    api.letterResult = throwError(() => new HttpErrorResponse({ status: 422, error: body }));
    const { fixture, page } = await render(api);

    page.querySelector<HTMLButtonElement>('app-cover-letter-panel button.write')!.click();
    await fixture.whenStable();

    const problem = page.querySelector('.letter-problem')?.textContent ?? '';
    expect(problem).toContain(message);
    expect(problem).toContain(detailText);
  });

  async function ask(fixture: { whenStable(): Promise<unknown> }, page: HTMLElement, text: string) {
    const field = page.querySelector<HTMLTextAreaElement>('app-chat-panel textarea')!;
    field.value = text;
    field.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    page.querySelector<HTMLButtonElement>('app-chat-panel button[type="submit"]')!.click();
    await fixture.whenStable();
  }

  it('asks about the shown tailored resume, sending the whole conversation each time', async () => {
    const api = new FakeApi();
    api.chatAnswers = [
      of({ answer: 'Foi reescrito do original 0.', suggestions: [] }),
      of({ answer: 'Nada foi omitido.', suggestions: [] }),
    ];
    const { fixture, page } = await render(api);

    await ask(fixture, page, 'Por que mudou?');
    await ask(fixture, page, 'Algo foi omitido?');

    expect(api.chatRequests.map((r) => r.ids)).toEqual([
      ['a1', 't2'],
      ['a1', 't2'],
    ]);
    expect(api.chatRequests[1].messages).toEqual([
      { role: 'user', text: 'Por que mudou?' },
      { role: 'assistant', text: 'Foi reescrito do original 0.' },
      { role: 'user', text: 'Algo foi omitido?' },
    ]);
    expect(page.querySelector('app-chat-panel')?.textContent).toContain('Nada foi omitido.');
  });

  it('when an answer fails, explains it and tries the same question again', async () => {
    const api = new FakeApi();
    api.chatAnswers = [
      throwError(
        () => new HttpErrorResponse({ status: 502, error: { code: 'chat_failed', error: 'x' } }),
      ),
      of({ answer: 'Agora sim.', suggestions: [] }),
    ];
    const { fixture, page } = await render(api);

    await ask(fixture, page, 'Por que mudou?');
    expect(page.querySelector('app-chat-panel [role="alert"]')?.textContent).toContain(
      'Claude não conseguiu responder',
    );
    page.querySelector<HTMLButtonElement>('app-chat-panel button.retry')!.click();
    await fixture.whenStable();

    expect(api.chatRequests[1].messages).toEqual([{ role: 'user', text: 'Por que mudou?' }]);
    expect(page.querySelector('app-chat-panel')?.textContent).toContain('Agora sim.');
  });

  const suggesting = () =>
    of({ answer: 'Confira.', suggestions: [{ text: 'Claude Code', unstated: [] }] });

  it('adds a confirmed fact to the base and generates again for the same job', async () => {
    const api = new FakeApi();
    api.chatAnswers = [suggesting()];
    const { fixture, page } = await render(api);
    expect(page.querySelector('app-additions-panel')).toBeNull();

    await ask(fixture, page, 'Uso o Claude Code para programar.');
    expect(api.added).toEqual([]); // nothing is saved before the Owner confirms
    page.querySelector<HTMLButtonElement>('button.add')!.click();
    await fixture.whenStable();

    expect(api.added).toEqual([{ skills: ['Claude Code'], highlights: [] }]);
    expect(page.textContent).toContain('versão 3');
    expect(api.created).toEqual([]); // generating costs: it waits for the click

    page.querySelector<HTMLButtonElement>('button.generate')!.click();
    await fixture.whenStable();

    expect(api.created).toEqual([
      { url: detail.jobPosting.url, description: detail.tailoredResumes[0].jobDescription },
    ]);
    expect(api.requestedIds).toEqual(['a1', 'a1']);
  });

  it('explains why a fact could not be added and keeps it on screen', async () => {
    const api = new FakeApi();
    api.chatAnswers = [suggesting()];
    api.addResult = throwError(
      () => new HttpErrorResponse({ status: 422, error: { error: 'x', details: ['nothing new'] } }),
    );
    const { fixture, page } = await render(api);

    await ask(fixture, page, 'Uso o Claude Code.');
    page.querySelector<HTMLButtonElement>('button.add')!.click();
    await fixture.whenStable();

    const panel = page.querySelector('app-additions-panel')!;
    expect(panel.querySelector('[role="alert"]')?.textContent).toContain('nothing new');
    expect(panel.querySelector('button.add')).not.toBeNull();
  });

  it('an answer without suggestions keeps the ones still to confirm', async () => {
    const api = new FakeApi();
    api.chatAnswers = [suggesting(), of({ answer: 'Ok.', suggestions: [] })];
    const { fixture, page } = await render(api);

    await ask(fixture, page, 'Uso o Claude Code.');
    await ask(fixture, page, 'E o Angular?');

    expect(page.querySelectorAll('.suggestion')).toHaveLength(1);
  });

  it('starts a new conversation for another tailored resume', async () => {
    const api = new FakeApi();
    const { fixture, page } = await render(api);
    await ask(fixture, page, 'Por que mudou?');

    [...page.querySelectorAll<HTMLButtonElement>('.generations button')][1].click();
    await fixture.whenStable();

    expect(page.querySelectorAll('app-chat-panel .message')).toHaveLength(0);
  });

  it('shows what generating the tailored resume cost', async () => {
    const { page } = await render(new FakeApi());

    expect(page.querySelector('.usage')?.textContent).toContain('Custo estimado');
    expect(page.querySelector('.usage')?.textContent).toContain('claude-haiku-5-5');
  });

  it('shows no cost for a tailored resume saved before it was recorded', async () => {
    const { fixture, page } = await render(new FakeApi());

    [...page.querySelectorAll<HTMLButtonElement>('.generations button')][1].click();
    await fixture.whenStable();

    expect(page.querySelector('.usage')).toBeNull();
  });

  it('switches to an older tailored resume and its own resume version', async () => {
    const api = new FakeApi();
    const { fixture, page } = await render(api);

    const buttons = page.querySelectorAll<HTMLButtonElement>('.generations button');
    expect(buttons).toHaveLength(2);
    expect(buttons[0].getAttribute('aria-pressed')).toBe('true');
    buttons[1].click();
    await fixture.whenStable();

    expect(api.requestedVersions).toEqual([2, 1]);
    expect(page.querySelector('.rewritten')?.textContent).toContain('rewritten oldest');
    expect(page.querySelector('.original')?.textContent).toContain('original of oldest');
    expect(page.querySelector('details')?.textContent).toContain('Old text.');
  });

  it('links to the printable version of the tailored resume shown', async () => {
    const { fixture, page } = await render(new FakeApi());
    const pdf = () => page.querySelector<HTMLAnchorElement>('a.pdf')!;
    expect(pdf().getAttribute('href')).toBe('/vagas/a1/curriculo/t2');

    page.querySelectorAll<HTMLButtonElement>('.generations button')[1].click();
    await fixture.whenStable();

    expect(pdf().getAttribute('href')).toBe('/vagas/a1/curriculo/t1');
  });

  it('still shows the tailored resume when the original cannot be loaded', async () => {
    const api = new FakeApi();
    api.versionFails = true;
    const { page } = await render(api);

    expect(page.querySelector('.rewritten')?.textContent).toContain('rewritten newest');
    expect(page.querySelector('.original')).toBeNull();
    expect(page.querySelector('[role="status"]')?.textContent).toContain(
      'Não consegui carregar o currículo original',
    );
  });

  it('says when the job posting does not exist', async () => {
    const api = new FakeApi();
    api.posting = throwError(() => new HttpErrorResponse({ status: 404 }));
    const { page } = await render(api);

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('Vaga não encontrada');
  });

  it('says when the job posting could not be loaded', async () => {
    const api = new FakeApi();
    api.posting = throwError(() => new HttpErrorResponse({ status: 500 }));
    const { page } = await render(api);

    expect(page.querySelector('[role="alert"]')?.textContent).toContain(
      'Não consegui carregar a vaga',
    );
  });
});
