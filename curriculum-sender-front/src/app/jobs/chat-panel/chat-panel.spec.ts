import { TestBed } from '@angular/core/testing';
import { ChatMessage } from '../../api/api.models';
import { ChatPanel } from './chat-panel';

const conversation: ChatMessage[] = [
  { role: 'user', text: 'Por que o highlight do PD Case mudou?' },
  { role: 'assistant', text: 'Ele foi reescrito do original 0 para destacar Java.' },
];

async function render(
  inputs: Partial<{ messages: ChatMessage[]; waiting: boolean; problem: string; full: boolean }>,
) {
  TestBed.configureTestingModule({ imports: [ChatPanel] });
  const fixture = TestBed.createComponent(ChatPanel);
  fixture.componentRef.setInput('messages', inputs.messages ?? []);
  fixture.componentRef.setInput('waiting', inputs.waiting ?? false);
  fixture.componentRef.setInput('problem', inputs.problem);
  fixture.componentRef.setInput('full', inputs.full ?? false);
  await fixture.whenStable();
  const asked: string[] = [];
  fixture.componentInstance.ask.subscribe((q) => asked.push(q));
  return { fixture, page: fixture.nativeElement as HTMLElement, asked };
}

async function type(fixture: { whenStable(): Promise<unknown> }, page: HTMLElement, text: string) {
  const field = page.querySelector<HTMLTextAreaElement>('textarea')!;
  field.value = text;
  field.dispatchEvent(new Event('input'));
  await fixture.whenStable();
}

describe('ChatPanel', () => {
  it('shows who said what, as text', async () => {
    const { page } = await render({ messages: conversation });

    const items = [...page.querySelectorAll('.message')];
    expect(items.map((m) => m.querySelector('.who')?.textContent?.trim())).toEqual([
      'Você',
      'Claude',
    ]);
    expect(items[1].textContent).toContain('reescrito do original 0');
  });

  it('sends the question trimmed and clears the field', async () => {
    const { fixture, page, asked } = await render({});

    await type(fixture, page, '  O que foi omitido?  ');
    page.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await fixture.whenStable();

    expect(asked).toEqual(['O que foi omitido?']);
    expect(page.querySelector<HTMLTextAreaElement>('textarea')!.value).toBe('');
  });

  it('does not send a blank question', async () => {
    const { fixture, page, asked } = await render({});

    await type(fixture, page, '   ');
    page.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await fixture.whenStable();

    expect(asked).toEqual([]);
  });

  it('offers ready questions', async () => {
    const { page, asked } = await render({});

    page.querySelector<HTMLButtonElement>('.suggestions button')!.click();

    expect(asked).toHaveLength(1);
  });

  it('locks while Claude answers', async () => {
    const { page } = await render({ messages: conversation.slice(0, 1), waiting: true });

    expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true);
    expect(page.querySelector('.working')).not.toBeNull();
  });

  it('shows the problem and offers to try again', async () => {
    const { fixture, page } = await render({
      messages: conversation.slice(0, 1),
      problem: 'Sem créditos.',
    });
    let retried = 0;
    fixture.componentInstance.retry.subscribe(() => retried++);

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('Sem créditos.');
    page.querySelector<HTMLButtonElement>('button.retry')!.click();

    expect(retried).toBe(1);
  });

  it('at the limit, asks for a new conversation', async () => {
    const { fixture, page } = await render({ messages: conversation, full: true });
    let reset = 0;
    fixture.componentInstance.reset.subscribe(() => reset++);

    expect(page.querySelector('textarea')).toBeNull();
    expect(page.textContent).toContain('limite');
    page.querySelector<HTMLButtonElement>('button.reset')!.click();

    expect(reset).toBe(1);
  });
});
