import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Observable, NEVER, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { JobPosting, MonthlyUsage, MonthlyUsageList } from '../../api/api.models';
import { JobList } from './job-list';

const postings: JobPosting[] = [
  {
    id: 'a1',
    url: 'https://jobs.example.com/1',
    title: 'Backend Go',
    company: 'Acme',
    createdAt: '2026-12-10T14:00:00Z',
  },
  {
    id: 'b2',
    url: 'javascript:alert(1)',
    title: '',
    company: '',
    createdAt: '2026-12-01T09:00:00Z',
  },
];

const december: MonthlyUsage = {
  month: '2026-12',
  generations: 2,
  imports: 1,
  coverLetters: 0,
  chatAnswers: 0,
  questionRounds: 0,
  inputTokens: 13000,
  outputTokens: 4500,
  costMicroUsd: 3550,
  unknownCost: 0,
};
const november: MonthlyUsage = { ...december, month: '2026-11', imports: 0, costMicroUsd: 2400 };
const spent = (months: MonthlyUsage[], spentMicroUsd = 0): Observable<MonthlyUsageList> =>
  of({ months, spentMicroUsd, limitMicroUsd: 1_000_000 });

// A hand-written fake of the service: the component only needs these methods.
async function render(response: Observable<JobPosting[]>, { wait = true, usage = spent([]) } = {}) {
  TestBed.configureTestingModule({
    imports: [JobList],
    providers: [
      provideRouter([]),
      {
        provide: ApiService,
        useValue: { listJobPostings: () => response, getMonthlyUsage: () => usage },
      },
    ],
  });
  const fixture = TestBed.createComponent(JobList);
  if (wait) {
    await fixture.whenStable(); // until the resource has its answer
  } else {
    fixture.detectChanges(); // one render; a pending request never becomes "stable"
  }
  return fixture.nativeElement as HTMLElement;
}

describe('JobList', () => {
  it('shows how much of the monthly limit is used, even with nothing saved', async () => {
    let page = await render(of(postings), { usage: spent([], 250_000) });
    // Intl writes a no-break space after the currency.
    const text = page.querySelector('.budget')?.textContent?.replaceAll('\u00a0', ' ');
    expect(text).toContain('US$ 0,25 de US$ 1,00');
    expect(page.querySelector('.budget.reached')).toBeNull();

    TestBed.resetTestingModule();
    page = await render(of(postings), { usage: spent([december], 1_010_000) });
    expect(page.querySelector('.budget.reached')?.textContent).toContain('dia 1º');
  });

  it('shows what Claude cost in the latest month, as an estimate', async () => {
    const page = await render(of(postings), { usage: spent([december, november]) });

    const spend = page.querySelector('.spend')!;
    expect(spend.textContent).toContain('Dezembro de 2026');
    expect(spend.textContent).toContain('2 gerações e 1 importação');
    expect(spend.textContent).toContain('Console'); // the real bill is there
    // Older months stay folded away.
    const older = spend.querySelector('details')!;
    expect(older.open).toBe(false);
    expect(older.textContent).toContain('Novembro de 2026');
  });

  it('shows no month when nothing was spent, and nothing when it cannot be read', async () => {
    let page = await render(of(postings));
    expect(page.querySelector('.spend')?.textContent).not.toContain('Gasto com o Claude ·');

    TestBed.resetTestingModule();
    page = await render(of(postings), { usage: throwError(() => new Error('down')) });
    expect(page.querySelector('.spend')).toBeNull();
    expect(page.querySelectorAll('li')).toHaveLength(2); // the list is not affected
  });

  it('lists each job posting, linking to its detail page', async () => {
    const page = await render(of(postings));

    const items = page.querySelectorAll('li');
    expect(items).toHaveLength(2);
    const detail = items[0].querySelector<HTMLAnchorElement>('a.detail')!;
    expect(detail.textContent).toContain('Backend Go');
    expect(detail.getAttribute('href')).toBe('/vagas/a1');
    expect(items[0].textContent).toContain('Acme');
    expect(items[0].textContent).toContain('10/12/2026');
  });

  it('opens the job link in a new tab without giving it access to this page', async () => {
    const page = await render(of(postings));

    const external = page.querySelectorAll('li')[0].querySelector<HTMLAnchorElement>('a.external')!;
    expect(external.getAttribute('href')).toBe('https://jobs.example.com/1');
    expect(external.getAttribute('target')).toBe('_blank');
    expect(external.getAttribute('rel')).toBe('noopener noreferrer');
  });

  it('shows a link that is not http(s) as text only', async () => {
    const page = await render(of(postings));

    const second = page.querySelectorAll('li')[1];
    expect(second.querySelector('a.external')).toBeNull();
    expect(second.textContent).toContain('javascript:alert(1)');
    expect(second.querySelector('a.detail')!.textContent).toContain('Vaga sem título');
  });

  describe('search', () => {
    const search = async (page: HTMLElement, text: string) => {
      const input = page.querySelector<HTMLInputElement>('input[type="search"]')!;
      input.value = text;
      input.dispatchEvent(new Event('input'));
      await TestBed.inject(ApplicationRef).whenStable();
    };
    const shown = (page: HTMLElement) =>
      [...page.querySelectorAll('.ledger li a.detail')].map((a) => a.textContent?.trim());

    it('filters the list as the Owner types', async () => {
      const page = await render(of(postings));

      await search(page, 'acme');

      expect(shown(page)).toEqual(['Backend Go']);
    });

    it('says when nothing matches and clears the search', async () => {
      const page = await render(of(postings));
      await search(page, 'kotlin');

      expect(page.querySelector('.ledger')).toBeNull();
      expect(page.textContent).toContain('Nenhuma vaga encontrada');

      page.querySelector<HTMLButtonElement>('button.clear-search')!.click();
      await TestBed.inject(ApplicationRef).whenStable();
      expect(shown(page)).toHaveLength(2);
      expect(page.querySelector<HTMLInputElement>('input[type="search"]')!.value).toBe('');
    });

    it('has no search field while there is no job', async () => {
      const page = await render(of([]));

      expect(page.querySelector('input[type="search"]')).toBeNull();
    });
  });

  it('says when there is no job yet', async () => {
    const page = await render(of([]));
    expect(page.textContent).toContain('Nenhuma vaga ainda');
  });

  it('says it is loading while the API has not answered', async () => {
    const page = await render(NEVER, { wait: false });
    expect(page.textContent).toContain('Carregando');
  });

  it('says when the list could not be loaded', async () => {
    const page = await render(throwError(() => new Error('offline')));
    expect(page.querySelector('[role="alert"]')?.textContent).toContain(
      'Não consegui carregar as vagas',
    );
  });
});
