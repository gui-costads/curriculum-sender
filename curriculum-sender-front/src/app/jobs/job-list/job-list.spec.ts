import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Observable, NEVER, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { JobPosting } from '../../api/api.models';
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

// A hand-written fake of the service: the component only needs this method.
async function render(response: Observable<JobPosting[]>, { wait = true } = {}) {
  TestBed.configureTestingModule({
    imports: [JobList],
    providers: [
      provideRouter([]),
      { provide: ApiService, useValue: { listJobPostings: () => response } },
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
