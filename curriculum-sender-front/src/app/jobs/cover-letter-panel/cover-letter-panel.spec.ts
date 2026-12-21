import { TestBed } from '@angular/core/testing';
import { CoverLetter } from '../../api/api.models';
import { CoverLetterPanel, letterText } from './cover-letter-panel';

const letter: CoverLetter = {
  id: 'c1',
  createdAt: '2026-12-21T18:00:00Z',
  paragraphs: [
    { text: 'Olá, equipe da Acme.', sources: [] },
    { text: 'Na Acme construí a API de cobrança.', sources: [{ experience: 0, highlight: 0 }] },
    { text: 'Ada', sources: [] },
  ],
  usage: { model: 'claude-haiku-5-5', inputTokens: 3000, outputTokens: 600, costMicroUsd: 600 },
};

async function render(inputs: { letter?: CoverLetter; writing?: boolean }) {
  TestBed.configureTestingModule({ imports: [CoverLetterPanel] });
  const fixture = TestBed.createComponent(CoverLetterPanel);
  fixture.componentRef.setInput('letter', inputs.letter);
  fixture.componentRef.setInput('writing', inputs.writing ?? false);
  await fixture.whenStable();
  return { fixture, page: fixture.nativeElement as HTMLElement };
}

describe('letterText', () => {
  it('joins the paragraphs with a blank line, ready to paste', () => {
    expect(letterText(letter)).toBe(
      'Olá, equipe da Acme.\n\nNa Acme construí a API de cobrança.\n\nAda',
    );
  });
});

describe('CoverLetterPanel', () => {
  it('without a letter, offers to write one', async () => {
    const { fixture, page } = await render({});
    let asked = 0;
    fixture.componentInstance.write.subscribe(() => asked++);

    const button = page.querySelector<HTMLButtonElement>('button.write')!;
    expect(button.textContent).toContain('Escrever carta');
    expect(page.querySelector('.letter')).toBeNull();
    button.click();

    expect(asked).toBe(1);
  });

  it('shows the letter as paragraphs, with its cost', async () => {
    const { page } = await render({ letter });

    const paragraphs = [...page.querySelectorAll('.letter p')].map((p) => p.textContent?.trim());
    expect(paragraphs).toEqual(letter.paragraphs.map((p) => p.text));
    expect(page.querySelector('.usage')?.textContent).toContain('Custo estimado');
  });

  it('copies the letter text', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { fixture, page } = await render({ letter });

    page.querySelector<HTMLButtonElement>('button.copy')!.click();
    await fixture.whenStable();

    expect(writeText).toHaveBeenCalledWith(letterText(letter));
    expect(page.querySelector('button.copy')?.textContent).toContain('Copiada');
  });

  it('says when copying fails, so the Owner selects the text by hand', async () => {
    const writeText = vi.fn().mockRejectedValue(new Error('denied'));
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { fixture, page } = await render({ letter });

    page.querySelector<HTMLButtonElement>('button.copy')!.click();
    await fixture.whenStable();

    expect(page.querySelector('[role="status"]')?.textContent).toContain('selecione o texto');
  });

  it('with a letter, asks before writing another (it costs again)', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const { fixture, page } = await render({ letter });
    let asked = 0;
    fixture.componentInstance.write.subscribe(() => asked++);

    page.querySelector<HTMLButtonElement>('button.write')!.click();
    expect(confirm).toHaveBeenCalled();
    expect(asked).toBe(0);

    confirm.mockReturnValue(true);
    page.querySelector<HTMLButtonElement>('button.write')!.click();
    expect(asked).toBe(1);
    confirm.mockRestore();
  });

  it('locks the button while writing', async () => {
    const { page } = await render({ writing: true });

    const button = page.querySelector<HTMLButtonElement>('button.write')!;
    expect(button.disabled).toBe(true);
    expect(page.querySelector('.working')?.textContent).toContain('Escrevendo');
  });
});
