import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Observable, of, throwError } from 'rxjs';
import { Account } from '../api/api.models';
import { ApiService } from '../api/api.service';
import { Session } from '../session/session';
import { AccountPage } from './account-page';

const account: Account = {
  email: 'ada@example.com',
  createdAt: '2026-12-01T12:00:00Z',
  recoveryCodesLeft: 2,
  sessions: [
    {
      createdAt: '2026-12-20T12:00:00Z',
      lastUsedAt: '2026-12-28T12:00:00Z',
      address: '203.0.113.7',
      current: true,
    },
    { createdAt: '2026-12-10T12:00:00Z', lastUsedAt: '2026-12-11T12:00:00Z', current: false },
  ],
  events: [
    { at: '2026-12-28T12:00:00Z', kind: 'password_accepted', address: '198.51.100.9' },
    { at: '2026-12-27T12:00:00Z', kind: 'something_new', address: '203.0.113.7' },
  ],
};
const refused = (status: number, code: string) =>
  throwError(() => new HttpErrorResponse({ status, error: { code, error: 'x' } }));

class FakeApi {
  calls: string[] = [];
  account: Observable<Account> = of(account);
  answer: Observable<undefined> = of(undefined);
  private did<T>(call: string, value: T): Observable<T> {
    this.calls.push(call);
    return new Observable((s) => {
      this.answer.subscribe({ next: () => s.next(value), error: (e) => s.error(e) });
      s.complete();
    });
  }
  getAccount() {
    this.calls.push('get');
    return this.account;
  }
  getMonthlyUsage = () => of({ months: [], spentMicroUsd: 250_000, limitMicroUsd: 1_000_000 });
  changePassword = (p: string, n: string) => this.did(`password ${p} ${n}`, undefined);
  offerSecondFactor = (p: string, c: string) =>
    this.did(`offer ${p} ${c}`, { key: 'ABCDEFGH', qr: { size: 33, path: 'M0 0h7v1h-7z' } });
  activateSecondFactor = (c: string) => this.did(`activate ${c}`, ['AAAA-BBBB']);
  renewRecoveryCodes = (p: string, c: string) => this.did(`codes ${p} ${c}`, ['CCCC-DDDD']);
  endOtherSessions = () => this.did('end', undefined);
  deleteAccount = (p: string, c: string) => this.did(`delete ${p} ${c}`, undefined);
}

async function render(api = new FakeApi()) {
  const session = { ended: 0, end: () => session.ended++ };
  TestBed.configureTestingModule({
    providers: [
      { provide: ApiService, useValue: api },
      { provide: Session, useValue: session },
    ],
  });
  const fixture = TestBed.createComponent(AccountPage);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const click = async (selector: string) => {
    page.querySelector<HTMLButtonElement>(selector)!.click();
    await fixture.whenStable();
  };
  const fill = async (values: Record<string, string>) => {
    for (const [id, value] of Object.entries(values)) {
      const input = page.querySelector<HTMLInputElement>('#' + id)!;
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
    await fixture.whenStable();
  };
  const text = () => page.textContent!.replace(/[\s\u00a0]+/g, ' ');
  return { api, session, page, click, fill, text };
}

describe('AccountPage', () => {
  it('shows the account, what was spent, the sessions and the recent accesses', async () => {
    const { page, text } = await render();
    expect(text()).toContain('ada@example.com');
    expect(text()).toContain('US$ 0,25 de US$ 1,00');
    expect(page.querySelectorAll('.sessions li')).toHaveLength(2);
    expect(page.querySelector('.sessions li')!.textContent).toContain('este navegador');
    expect(text()).toContain('Restam 2');
    // A right password without the code after it deserves an explanation.
    expect(page.querySelector('.events li')!.textContent).toContain('Senha certa');
    expect(page.querySelector('.events li')!.textContent).toContain('198.51.100.9');
    expect(page.querySelectorAll('.events li')[1].textContent).toContain('something_new');
    expect(page.querySelector('form')).toBeNull(); // nothing asks for a password yet
  });

  it('changes the password, checking the new one before sending', async () => {
    const { api, fill, click, text } = await render();
    await click('.change-password');
    await fill({ current: 'old', password: 'girafa telhado violino', repeated: 'different' });
    expect(text()).toContain('não são iguais');
    await fill({ current: 'old', password: 'curta', repeated: 'curta' });
    expect(api.calls).toEqual(['get']);
    await fill({
      current: 'old',
      password: 'girafa telhado violino',
      repeated: 'girafa telhado violino',
    });
    expect(api.calls).toEqual(['get', 'password old girafa telhado violino', 'get']);
    expect(text()).toContain('Senha trocada');
  });

  it('says the password is wrong, without mentioning an e-mail nobody typed', async () => {
    const { api, page, click, fill, text } = await render();
    api.answer = refused(401, 'credentials_invalid');
    await click('.renew-codes');
    await fill({ 'confirm-password': 'x', 'confirm-code': '123456' });
    expect(page.querySelector('[role=alert]')!.textContent).toContain('Senha incorreta');
    expect(text()).not.toContain('CCCC-DDDD');
    expect(page.querySelector('form')).not.toBeNull(); // to correct it
    // The secrets do not stay on the screen.
    expect(page.querySelector<HTMLInputElement>('#confirm-password')!.value).toBe('');
  });

  it('renews the recovery codes and keeps them until they were stored', async () => {
    const { api, page, click, fill, text } = await render();
    await click('.renew-codes');
    await fill({ 'confirm-password': 'p', 'confirm-code': '123456' });
    expect(api.calls).toContain('codes p 123456');
    expect(text()).toContain('CCCC-DDDD');
    expect(page.querySelector('.change-password')).toBeNull(); // one thing at a time
    await click('.kept');
    expect(text()).not.toContain('CCCC-DDDD');
  });

  it('changes the app in two steps and shows the new codes', async () => {
    const { api, page, click, fill, text } = await render();
    await click('.change-factor');
    await fill({ 'confirm-password': 'p', 'confirm-code': '123456' });
    expect(page.querySelector('svg')).not.toBeNull();
    await fill({ 'account-code': '654321' });
    expect(api.calls).toContain('activate 654321');
    expect(text()).toContain('AAAA-BBBB');
  });

  it('starts the change of app over when it took too long', async () => {
    const { api, page, click, fill } = await render();
    await click('.change-factor');
    await fill({ 'confirm-password': 'p', 'confirm-code': '123456' });
    api.answer = refused(401, 'sign_in_expired');
    await fill({ 'account-code': '654321' });
    expect(page.querySelector('svg')).toBeNull();
    expect(page.querySelector('[role=alert]')!.textContent).toContain('demorou demais');
  });

  it('ends the other sessions', async () => {
    const { api, click } = await render();
    await click('.end-others');
    expect(api.calls).toEqual(['get', 'end', 'get']);
  });

  it('deletes only after saying what is lost, then leaves', async () => {
    const { api, session, click, fill, text } = await render();
    await click('.delete-account');
    expect(text()).toContain('não dá para desfazer');
    api.answer = refused(401, 'code_invalid');
    await fill({ 'confirm-password': 'p', 'confirm-code': '1' });
    expect(session.ended).toBe(0);
    api.answer = of(undefined);
    await fill({ 'confirm-password': 'p', 'confirm-code': '123456' });
    expect(api.calls.at(-1)).toBe('delete p 123456');
    expect(session.ended).toBe(1);
  });

  it('says so when the account cannot be read', async () => {
    const api = new FakeApi();
    api.account = throwError(() => new Error('down'));
    const { page } = await render(api);
    expect(page.querySelector('[role=alert]')).not.toBeNull();
  });
});
