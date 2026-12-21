import { TestBed } from '@angular/core/testing';
import { JobCoverage } from '../../api/api.models';
import { CoveragePanel } from './coverage-panel';

async function render(coverage: JobCoverage, ignored: string[] = []) {
  const fixture = TestBed.createComponent(CoveragePanel);
  fixture.componentRef.setInput('coverage', coverage);
  fixture.componentRef.setInput('ignored', ignored);
  const events: string[] = [];
  fixture.componentInstance.ignore.subscribe((t) => events.push('ignore ' + t));
  fixture.componentInstance.restore.subscribe((t) => events.push('restore ' + t));
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const terms = (group: string) =>
    [...page.querySelectorAll(`.${group} li .term`)].map((e) => e.textContent?.trim());
  const button = (label: string) =>
    [...page.querySelectorAll('button')].find((b) => b.getAttribute('aria-label') === label);
  return { page, terms, button, events };
}

const none: JobCoverage = { used: [], unused: [], missing: [], unsure: [] };

describe('CoveragePanel', () => {
  it('lists the job terms by where they are', async () => {
    const { terms } = await render({
      used: ['Go'],
      unused: ['PostgreSQL'],
      missing: ['AWS', 'S3'],
      unsure: ['Kotlin'],
    });

    expect(terms('used')).toEqual(['Go']);
    expect(terms('unused')).toEqual(['PostgreSQL']);
    expect(terms('missing')).toEqual(['AWS', 'S3']);
    expect(terms('unsure')).toEqual(['Kotlin']);
  });

  it('reminds the Owner to add only what is true', async () => {
    const { page } = await render({ ...none, missing: ['AWS'] });

    expect(page.textContent).toContain('só o que for verdade');
  });

  it('hides an empty group', async () => {
    const { page } = await render({ ...none, used: ['Go'] });

    expect(page.querySelector('.missing')).toBeNull();
    expect(page.querySelector('.unsure')).toBeNull();
  });

  // Words that are not technologies (the company, a footer's social
  // networks) can be hidden; the list is kept by the API.
  it('offers to ignore a term the base resume lacks', async () => {
    const { button, events } = await render({ ...none, missing: ['TAG'], unsure: ['Facebook'] });

    button('Ignorar Facebook')!.click();
    button('Ignorar TAG')!.click();

    expect(events).toEqual(['ignore Facebook', 'ignore TAG']);
  });

  it('does not offer to ignore what the resumes already have', async () => {
    const { button } = await render({ ...none, used: ['Go'], unused: ['SQL'] });

    expect(button('Ignorar Go')).toBeUndefined();
    expect(button('Ignorar SQL')).toBeUndefined();
  });

  it('lists the ignored terms and lets the Owner bring one back', async () => {
    const { page, button, events } = await render({ ...none, used: ['Go'] }, [
      'Facebook',
      'Linkedin',
    ]);

    expect(page.querySelector('.ignored summary')?.textContent).toContain('2');
    button('Voltar a mostrar Linkedin')!.click();

    expect(events).toEqual(['restore Linkedin']);
  });

  it('hides the ignored list when it is empty', async () => {
    const { page } = await render({ ...none, used: ['Go'] });

    expect(page.querySelector('.ignored')).toBeNull();
  });

  it('says when the job has no terms it can recognise', async () => {
    const { page } = await render(none);

    expect(page.textContent).toContain('Não encontrei termos técnicos');
  });
});
