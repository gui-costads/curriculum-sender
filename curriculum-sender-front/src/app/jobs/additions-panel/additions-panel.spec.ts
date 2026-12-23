import { TestBed } from '@angular/core/testing';
import { Additions, Suggestion } from '../../api/api.models';
import { AdditionsPanel } from './additions-panel';

const acme = { company: 'Acme', role: 'Dev', startDate: '2025-07' };
const suggestions: Suggestion[] = [
  { text: 'Claude Code', unstated: [] },
  { text: 'Usei o Claude Code na Acme.', experience: acme, unstated: [] },
  { text: 'Kubernetes', unstated: ['Kubernetes'] },
];

async function render(
  inputs: Partial<{
    suggestions: Suggestion[];
    saving: boolean;
    problem: string;
    savedVersion: number;
    generating: boolean;
  }> = {},
) {
  TestBed.configureTestingModule({ imports: [AdditionsPanel] });
  const fixture = TestBed.createComponent(AdditionsPanel);
  for (const [name, value] of Object.entries({ suggestions, ...inputs })) {
    fixture.componentRef.setInput(name, value);
  }
  await fixture.whenStable();
  const added: Additions[] = [];
  fixture.componentInstance.add.subscribe((a) => added.push(a));
  const page = fixture.nativeElement as HTMLElement;
  const button = () => page.querySelector<HTMLButtonElement>('button.add')!;
  return { fixture, page, added, button };
}

describe('AdditionsPanel', () => {
  it('shows each suggestion, where it goes and what the Owner did not say', async () => {
    const { page } = await render();

    const items = [...page.querySelectorAll('.suggestion')];
    expect(items).toHaveLength(3);
    expect(items[0].textContent).toContain('Skill');
    expect(items[1].textContent).toContain('Acme');
    expect(items[2].querySelector('.unstated')?.textContent).toContain('Kubernetes');
    expect(items[0].querySelector('.unstated')).toBeNull();
  });

  it('adds only what is checked: what the Owner did not say starts unchecked', async () => {
    const { fixture, button, added } = await render();

    button().click();
    await fixture.whenStable();

    expect(added).toEqual([
      {
        skills: ['Claude Code'],
        highlights: [{ text: 'Usei o Claude Code na Acme.', experience: acme }],
      },
    ]);
  });

  it('sends the text as the Owner edited it', async () => {
    const { fixture, page, button, added } = await render();
    const field = page.querySelectorAll<HTMLTextAreaElement>('textarea')[1];
    field.value = '  Revisei código gerado com o Claude Code. ';
    field.dispatchEvent(new Event('input'));
    await fixture.whenStable();

    button().click();
    await fixture.whenStable();

    expect(added[0].highlights[0].text).toBe('Revisei código gerado com o Claude Code.');
  });

  it('with nothing checked, there is nothing to add', async () => {
    const { button } = await render({ suggestions: [suggestions[2]] });

    expect(button().disabled).toBe(true);
  });

  it('refuses a text over the limit', async () => {
    const { fixture, page, button } = await render();
    const field = page.querySelector<HTMLTextAreaElement>('textarea')!;
    field.value = 'a'.repeat(101);
    field.dispatchEvent(new Event('input'));
    await fixture.whenStable();

    expect(button().disabled).toBe(true);
    expect(page.textContent).toContain('No máximo 100 caracteres');
  });

  it('after saving, offers to generate again', async () => {
    const { fixture, page } = await render({ savedVersion: 5 });
    let generated = 0;
    fixture.componentInstance.generate.subscribe(() => generated++);

    expect(page.textContent).toContain('versão 5');
    expect(page.querySelector('button.add')).toBeNull();
    page.querySelector<HTMLButtonElement>('button.generate')!.click();

    expect(generated).toBe(1);
  });

  it('locks while saving and while generating', async () => {
    const saving = await render({ saving: true });
    expect(saving.button().disabled).toBe(true);
    TestBed.resetTestingModule();

    const { page } = await render({ savedVersion: 5, generating: true });
    expect(page.querySelector<HTMLButtonElement>('button.generate')!.disabled).toBe(true);
    expect(page.querySelector('.working')).not.toBeNull();
  });
});
