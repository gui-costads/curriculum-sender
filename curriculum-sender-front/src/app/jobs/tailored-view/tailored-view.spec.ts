import { TestBed } from '@angular/core/testing';
import { Resume, TailoredContent } from '../../api/api.models';
import { TailoredView } from './tailored-view';

const contact = { email: 'ada@example.com', phone: '', location: '', links: [] };

const original: Resume = {
  name: 'Ada Lovelace',
  headline: 'Developer',
  summary: 'Backend dev.',
  contact,
  skills: ['Go', 'SQL', 'Java'],
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: ['Built the API', 'Cut costs by 40%'],
    },
  ],
  projects: [
    {
      name: 'Engine',
      url: 'https://github.com/ada/engine',
      highlights: ['Wrote it in Go', 'Tested it'],
    },
  ],
  education: [{ institution: 'USP', degree: 'BSc', startDate: '2016-01', endDate: '2020-12' }],
  certifications: [],
  languages: [{ name: 'English', level: 'Fluent' }],
};

const tailored: TailoredContent = {
  ...original,
  headline: 'Go backend developer',
  summary: 'Builds APIs in Go.',
  skills: ['Go', 'SQL'],
  experiences: [
    { ...original.experiences[0], highlights: [{ text: 'Reduced costs by 40%', source: 1 }] },
  ],
  projects: [
    { ...original.projects[0], highlights: [{ text: 'Covered it with tests', source: 1 }] },
  ],
};

async function render(inputs: { tailored: TailoredContent; original?: Resume }) {
  const fixture = TestBed.createComponent(TailoredView);
  fixture.componentRef.setInput('tailored', inputs.tailored);
  fixture.componentRef.setInput('original', inputs.original);
  await fixture.whenStable();
  return fixture.nativeElement as HTMLElement;
}

describe('TailoredView', () => {
  it('shows the tailored headline, summary and skills', async () => {
    const page = await render({ tailored, original });

    expect(page.textContent).toContain('Ada Lovelace');
    expect(page.textContent).toContain('Go backend developer');
    expect(page.textContent).toContain('Builds APIs in Go.');
    const skills = [...page.querySelectorAll('.skills li')].map((li) => li.textContent?.trim());
    expect(skills).toEqual(['Go', 'SQL']);
  });

  it('shows each experience with each highlight next to its original', async () => {
    const page = await render({ tailored, original });

    const exp = page.querySelector('.experience')!;
    expect(exp.textContent).toContain('Dev');
    expect(exp.textContent).toContain('Acme');
    expect(exp.textContent).toContain('01/2022 – atual');
    const pair = exp.querySelector('.highlight')!;
    expect(pair.querySelector('.rewritten')?.textContent).toContain('Reduced costs by 40%');
    expect(pair.querySelector('.original')?.textContent).toContain('Cut costs by 40%');
  });

  it('shows each project with its link and each highlight next to its original', async () => {
    const page = await render({ tailored, original });

    const project = page.querySelector('.project')!;
    expect(project.textContent).toContain('Engine');
    expect(project.querySelector('a')?.getAttribute('href')).toBe('https://github.com/ada/engine');
    expect(project.querySelector('.rewritten')?.textContent).toContain('Covered it with tests');
    expect(project.querySelector('.original')?.textContent).toContain('Tested it');
  });

  // What the rewrite changed, word by word: added words in the rewritten text,
  // dropped words in the original.
  it('marks the words the rewrite changed', async () => {
    const page = await render({ tailored, original });

    const pair = page.querySelector('.highlight')!;
    const marked = (sel: string, tag: string) =>
      [...pair.querySelectorAll(`${sel} ${tag}`)].map((e) => e.textContent?.trim());
    expect(marked('.rewritten', 'ins')).toEqual(['Reduced']);
    expect(marked('.original', 'del')).toEqual(['Cut']);
  });

  it('marks nothing when the original is unavailable', async () => {
    const page = await render({ tailored });

    expect(page.querySelector('.highlight ins')).toBeNull();
  });

  it('never renders a marked highlight as HTML', async () => {
    const evil = structuredClone(tailored);
    evil.experiences[0].highlights[0].text = 'Cut costs <img src=x onerror="alert(1)"> by 40%';
    const page = await render({ tailored: evil, original });

    expect(page.querySelector('img')).toBeNull();
    expect(page.querySelector('.rewritten')?.textContent).toContain('<img src=x');
  });

  it('shows education and languages', async () => {
    const page = await render({ tailored, original });

    expect(page.textContent).toContain('BSc');
    expect(page.textContent).toContain('USP');
    expect(page.textContent).toContain('English');
    expect(page.textContent).toContain('Fluent');
  });

  it('still shows the rewritten text when the original is unavailable', async () => {
    const page = await render({ tailored });

    const pair = page.querySelector('.highlight')!;
    expect(pair.querySelector('.rewritten')?.textContent).toContain('Reduced costs by 40%');
    expect(pair.querySelector('.original')).toBeNull();
  });

  // Text from the API (written by Claude from a job page) is shown as text:
  // Angular's {{ }} escapes it, so markup never becomes HTML.
  it('never renders resume text as HTML', async () => {
    const evil = { ...tailored, summary: '<img src=x onerror="alert(1)">' };
    const page = await render({ tailored: evil, original });

    expect(page.querySelector('img')).toBeNull();
    expect(page.textContent).toContain('<img src=x onerror="alert(1)">');
  });
});
