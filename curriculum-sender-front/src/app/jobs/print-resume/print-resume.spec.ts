import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { Observable, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { JobPostingDetail, TailoredContent } from '../../api/api.models';
import { PrintResume } from './print-resume';

const resume: TailoredContent = {
  name: 'Ada Lovelace',
  headline: 'Backend Developer',
  summary: 'Builds APIs.',
  contact: {
    email: 'ada@example.com',
    phone: '+55 11 0000-0000',
    location: 'Curitiba, PR',
    links: [
      { label: 'GitHub', url: 'https://github.com/ada' },
      { label: 'Evil', url: 'javascript:alert(1)' },
    ],
  },
  skills: ['Go', 'PostgreSQL'],
  experiences: [
    {
      company: 'Acme',
      role: 'Developer',
      startDate: '2020-03',
      endDate: null,
      highlights: [{ text: 'Cut the build from 20 to 8 minutes.', source: 1 }],
    },
    {
      company: 'Beta',
      role: 'Intern',
      startDate: '2017-08',
      endDate: '2020-02',
      highlights: [],
    },
  ],
  projects: [
    {
      name: 'Engine',
      url: 'https://github.com/ada/engine',
      highlights: [{ text: 'Built with Claude Code.', source: 0 }],
    },
    { name: 'Notes', url: 'javascript:alert(2)', highlights: [] },
  ],
  education: [
    { institution: 'USP', degree: 'Computer Science', startDate: '2013-02', endDate: '2016-11' },
  ],
  certifications: [{ name: 'Example Cloud Basics', issuer: 'Example', date: '2021-05' }],
  languages: [{ name: 'Inglês', level: 'C1' }],
};

const detail: JobPostingDetail = {
  jobPosting: {
    id: 'a1',
    url: 'https://jobs.example.com/1',
    title: 'Go Developer',
    company: 'Contoso',
    createdAt: '',
  },
  tailoredResumes: [
    { id: 't2', resumeVersion: 4, jobDescription: '', createdAt: '', resume },
    {
      id: 't1',
      resumeVersion: 3,
      jobDescription: '',
      createdAt: '',
      resume: { ...resume, headline: 'Older' },
    },
  ],
};

async function render(tailoredId: string, answer: Observable<JobPostingDetail> = of(detail)) {
  TestBed.configureTestingModule({
    imports: [PrintResume],
    providers: [
      provideRouter([]),
      { provide: ApiService, useValue: { getJobPosting: () => answer } },
    ],
  });
  const fixture = TestBed.createComponent(PrintResume);
  fixture.componentRef.setInput('id', 'a1');
  fixture.componentRef.setInput('tailoredId', tailoredId);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const text = () => page.textContent!.replace(/\s+/g, ' ');
  return { fixture, page, text };
}

describe('PrintResume', () => {
  it('lays out the chosen tailored resume as a document', async () => {
    const { page, text } = await render('t2');

    expect(page.querySelector('h1')?.textContent).toContain('Ada Lovelace');
    expect(text()).toContain('Backend Developer');
    expect(text()).toContain('ada@example.com');
    expect(text()).toContain('Curitiba, PR');
    expect(text()).toContain('Builds APIs.');
    expect(text()).toContain('Go · PostgreSQL');
    expect(text()).toContain('Developer — Acme');
    expect(text()).toContain('03/2020 – atual');
    expect(text()).toContain('08/2017 – 02/2020');
    expect(text()).toContain('Cut the build from 20 to 8 minutes.');
    expect(text()).toContain('Computer Science — USP');
    expect(text()).toContain('Example Cloud Basics — Example (05/2021)');
    expect(text()).toContain('Inglês: C1');
    expect(text()).not.toContain('Older');
  });

  it('only links http(s) addresses', async () => {
    const { page, text } = await render('t2');

    const links = [...page.querySelectorAll<HTMLAnchorElement>('.contact a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      'mailto:ada@example.com',
      'https://github.com/ada',
    ]);
    expect(text()).toContain('javascript:alert(1)'); // shown as text, never as a link
  });

  it('has the projects, with http(s) links only', async () => {
    const { fixture, page, text } = await render('t2');

    expect(text()).toContain('Projetos');
    expect(text()).toContain('Built with Claude Code.');
    const links = [...page.querySelectorAll<HTMLAnchorElement>('.project a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['https://github.com/ada/engine']);

    page.querySelector<HTMLButtonElement>('button.lang-en')!.click();
    await fixture.whenStable();
    expect(text()).toContain('Projects');
  });

  it('switches the section headings to English', async () => {
    const { fixture, page, text } = await render('t2');
    expect(text()).toContain('Experiência');

    page.querySelector<HTMLButtonElement>('button.lang-en')!.click();
    await fixture.whenStable();

    expect(text()).toContain('Experience');
    expect(text()).toContain('03/2020 – Present');
    expect(text()).not.toContain('Experiência');
  });

  it('opens the print dialog, where the browser saves the PDF', async () => {
    const print = vi.spyOn(window, 'print').mockImplementation(() => undefined);
    const { page } = await render('t2');

    page.querySelector<HTMLButtonElement>('button.print')!.click();

    expect(print).toHaveBeenCalledOnce();
    print.mockRestore();
  });

  it('names the file after the person and the company', async () => {
    await render('t2');

    expect(TestBed.inject(Title).getTitle()).toBe('Currículo - Ada Lovelace - Contoso');
  });

  it('says so when the tailored resume does not exist', async () => {
    const { text } = await render('nope');
    expect(text()).toContain('Currículo não encontrado');
  });

  it('says so when the job posting does not exist', async () => {
    const { text } = await render(
      't2',
      throwError(() => new HttpErrorResponse({ status: 404 })),
    );
    expect(text()).toContain('Currículo não encontrado');
  });
});
