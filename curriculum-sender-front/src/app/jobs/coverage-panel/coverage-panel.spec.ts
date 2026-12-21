import { TestBed } from '@angular/core/testing';
import { JobCoverage } from '../../api/api.models';
import { CoveragePanel } from './coverage-panel';

async function render(coverage: JobCoverage) {
  const fixture = TestBed.createComponent(CoveragePanel);
  fixture.componentRef.setInput('coverage', coverage);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const terms = (group: string) =>
    [...page.querySelectorAll(`.${group} li`)].map((li) => li.textContent?.trim());
  return { page, terms };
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

  it('says when the job has no terms it can recognise', async () => {
    const { page } = await render(none);

    expect(page.textContent).toContain('Não encontrei termos técnicos');
  });
});
