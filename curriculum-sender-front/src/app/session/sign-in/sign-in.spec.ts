import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Session, SignInStep } from '../session';
import { SignIn } from './sign-in';

class FakeSession {
  state = signal('signed-out');
  email = signal<string | null>(null);
  step = signal<SignInStep | null>(null);
  asked: string[][] = [];
  codes: string[] = [];
  finished = 0;
  answer: () => Promise<void> = async () => undefined;

  signIn(email: string, password: string) {
    this.asked.push([email, password]);
    return this.answer();
  }

  enterCode(code: string) {
    this.codes.push(code);
    return this.answer();
  }

  finish() {
    this.finished++;
  }
}

async function render(session: FakeSession) {
  TestBed.configureTestingModule({ providers: [{ provide: Session, useValue: session }] });
  const fixture = TestBed.createComponent(SignIn);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const input = (id: string) => page.querySelector<HTMLInputElement>('#' + id)!;
  const send = async (email: string, password: string) => {
    for (const [id, value] of [
      ['account-email', email],
      ['account-password', password],
    ]) {
      input(id).value = value;
      input(id).dispatchEvent(new Event('input'));
    }
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
  };
  return { fixture, page, input, send };
}

describe('SignIn', () => {
  it('signs in with what was typed, in fields a password manager knows', async () => {
    const session = new FakeSession();
    const { page, input, send } = await render(session);

    expect(input('account-email').autocomplete).toBe('username');
    expect(input('account-password').type).toBe('password');
    expect(input('account-password').autocomplete).toBe('current-password');
    expect(page.textContent).not.toContain('Sua sessão terminou');
    await send('ada@example.com', ' cavalo bateria ');

    expect(session.asked).toEqual([['ada@example.com', ' cavalo bateria ']]); // spaces count in a password
  });

  it('asks for both fields before calling the API', async () => {
    const session = new FakeSession();
    const { page, send } = await render(session);
    await send('', '');

    expect(session.asked).toEqual([]);
    expect(page.querySelectorAll('.field-error')).toHaveLength(2);
  });

  it('explains a refusal, keeps the e-mail and clears the password', async () => {
    const session = new FakeSession();
    session.answer = () =>
      Promise.reject(
        new HttpErrorResponse({ status: 401, error: { code: 'credentials_invalid', error: 'x' } }),
      );
    const { page, input, send } = await render(session);
    await send('ada@example.com', 'wrong');

    expect(page.querySelector('[role="alert"]')?.textContent).toContain(
      'E-mail ou senha incorretos',
    );
    expect(input('account-email').value).toBe('ada@example.com');
    expect(input('account-password').value).toBe('');
    expect(page.querySelectorAll('.field-error')).toHaveLength(0); // one message is enough
    expect(page.querySelector<HTMLButtonElement>('button')!.disabled).toBe(false);
  });

  it('says that nothing was lost when the session ended', async () => {
    const session = new FakeSession();
    session.state.set('locked');
    session.email.set('ada@example.com');
    const { page, input } = await render(session);

    expect(page.textContent).toContain('Sua sessão terminou');
    expect(input('account-email').value).toBe('ada@example.com');
  });

  it('asks for the code after the password and explains a wrong one', async () => {
    const session = new FakeSession();
    session.step.set({ kind: 'code', email: 'ada@example.com' });
    const { fixture, page, input } = await render(session);
    expect(page.querySelector('#account-password')).toBeNull();
    expect(input('account-code').autocomplete).toBe('one-time-code');

    session.answer = () =>
      Promise.reject(
        new HttpErrorResponse({ status: 401, error: { code: 'code_invalid', error: 'x' } }),
      );
    input('account-code').value = '123456';
    input('account-code').dispatchEvent(new Event('input'));
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();

    expect(session.codes).toEqual(['123456']);
    expect(page.querySelector('[role="alert"]')?.textContent).toContain('código');

    page.querySelector<HTMLButtonElement>('button.start-again')!.click();
    await fixture.whenStable();
    expect(session.step()).toBeNull();
    expect(page.querySelector('#account-password')).not.toBeNull();
    expect(page.querySelector('[role="alert"]')).toBeNull();
  });

  it('shows the recovery codes until the person says they are kept', async () => {
    const session = new FakeSession();
    session.step.set({ kind: 'codes', email: 'ada@example.com', codes: ['AAAA-1', 'BBBB-2'] });
    const { page } = await render(session);
    expect(page.textContent).toContain('AAAA-1');
    expect(page.textContent).toContain('BBBB-2');
    page.querySelector<HTMLButtonElement>('button.kept')!.click();
    expect(session.finished).toBe(1);
  });
});
