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
    phone: '+55 98 0000-0000',
    location: 'São Luís, MA',
    links: [
      { label: 'GitHub', url: 'https://github.com/ada' },
      { label: 'Evil', url: 'javascript:alert(1)' },
    ],
  },
  skills: ['Java', 'Spring Boot'],
  experiences: [
    {
      company: 'Acme',
      role: 'Developer',
      startDate: '2023-12',
      endDate: null,
      highlights: [{ text: 'Raised coverage from 5% to 70%.', source: 1 }],
    },
    {
      company: 'Beta',
      role: 'Intern',
      startDate: '2022-01',
      endDate: '2023-06',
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
    { institution: 'UFMA', degree: 'Computer Science', startDate: '2018-03', endDate: '2022-12' },
  ],
  certifications: [{ name: 'AWS Cloud Practitioner', issuer: 'AWS', date: '2024-12' }],
  languages: [{ name: 'Inglês', level: 'B2' }],
};

const detail: JobPostingDetail = {
  jobPosting: {
    id: 'a1',
    url: 'https://jobs.example.com/1',
    title: 'Java Jr',
    company: 'Estapar',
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
    expect(text()).toContain('São Luís, MA');
    expect(text()).toContain('Builds APIs.');
    expect(text()).toContain('Java · Spring Boot');
    expect(text()).toContain('Developer — Acme');
    expect(text()).toContain('12/2023 – atual');
    expect(text()).toContain('01/2022 – 06/2023');
    expect(text()).toContain('Raised coverage from 5% to 70%.');
    expect(text()).toContain('Computer Science — UFMA');
    expect(text()).toContain('AWS Cloud Practitioner — AWS (12/2024)');
    expect(text()).toContain('Inglês: B2');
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
    expect(text()).toContain('12/2023 – Present');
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

    expect(TestBed.inject(Title).getTitle()).toBe('Currículo - Ada Lovelace - Estapar');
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
