import { DatePipe } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { Observable, firstValueFrom } from 'rxjs';
import { SecondFactorSetup } from '../api/api.models';
import { ApiService, apiError } from '../api/api.service';
import { RecoveryCodes } from '../session/recovery-codes/recovery-codes';
import { SecondFactor } from '../session/second-factor/second-factor';
import { Session } from '../session/session';
import { sessionErrorMessage } from '../session/session-errors';
import { PageHeader } from '../shared/ui/page-header';
import { ProblemBox } from '../shared/ui/problem-box';
import { describeBudget } from '../shared/usage';
import { ChangePassword } from './change-password';
import { ConfirmForm, Confirmation } from './confirm-form';
import { describeEvent } from './security-events';

/** What is being changed. One at a time, so there is one place to type a password. */
type Change =
  | { kind: 'password' | 'factor' | 'renew' | 'delete' }
  | { kind: 'setup'; setup: SecondFactorSetup }
  | { kind: 'codes'; codes: string[]; lead: string };

/** "Minha conta": the password, the second factor, where it is open, and leaving for good. */
@Component({
  selector: 'app-account-page',
  imports: [
    ChangePassword,
    ConfirmForm,
    DatePipe,
    PageHeader,
    ProblemBox,
    RecoveryCodes,
    SecondFactor,
  ],
  templateUrl: './account-page.html',
  styleUrl: './account-page.css',
})
export class AccountPage {
  private readonly api = inject(ApiService);
  private readonly session = inject(Session);

  protected readonly account = rxResource({ stream: () => this.api.getAccount() });
  private readonly usage = rxResource({ stream: () => this.api.getMonthlyUsage() });
  protected readonly budget = computed(() => {
    const usage = this.usage.hasValue() ? this.usage.value() : undefined;
    return usage ? describeBudget(usage) : null;
  });

  protected readonly change = signal<Change | null>(null);
  protected readonly sending = signal(false);
  protected readonly problem = signal<string | null>(null);
  protected readonly done = signal<string | null>(null);
  protected readonly describeEvent = describeEvent;

  protected start(kind: 'password' | 'factor' | 'renew' | 'delete'): void {
    this.problem.set(null);
    this.done.set(null);
    this.change.set({ kind });
  }

  protected close(): void {
    this.problem.set(null);
    this.change.set(null);
  }

  protected changePassword({ current, password }: { current: string; password: string }) {
    return this.run(this.api.changePassword(current, password), () => {
      this.finish('Senha trocada. As outras sessões foram encerradas.');
    });
  }

  protected offer({ password, code }: Confirmation) {
    return this.run(this.api.offerSecondFactor(password, code), (setup) =>
      this.change.set({ kind: 'setup', setup }),
    );
  }

  protected activate(code: string) {
    return this.run(this.api.activateSecondFactor(code), (codes) =>
      this.change.set({ kind: 'codes', codes, lead: 'O aplicativo novo está ativo.' }),
    );
  }

  protected renew({ password, code }: Confirmation) {
    return this.run(this.api.renewRecoveryCodes(password, code), (codes) =>
      this.change.set({ kind: 'codes', codes, lead: 'Os códigos antigos não valem mais.' }),
    );
  }

  protected endOthers() {
    this.done.set(null);
    return this.run(this.api.endOtherSessions(), () =>
      this.finish('As outras sessões foram encerradas.'),
    );
  }

  protected erase({ password, code }: Confirmation) {
    return this.run(this.api.deleteAccount(password, code), () => this.session.end());
  }

  protected finish(message: string | null): void {
    this.change.set(null);
    this.done.set(message);
    this.account.reload();
  }

  private async run<T>(request: Observable<T>, then: (answer: T) => void): Promise<void> {
    if (this.sending()) {
      return;
    }
    this.sending.set(true);
    this.problem.set(null);
    try {
      then(await firstValueFrom(request));
    } catch (err) {
      this.problem.set(this.explain(err));
    } finally {
      this.sending.set(false);
    }
  }

  private explain(err: unknown): string {
    switch (apiError(err).code) {
      case 'credentials_invalid':
        return 'Senha incorreta.';
      case 'sign_in_expired':
        this.change.set(null);
        return 'A troca do aplicativo demorou demais. O anterior continua valendo: comece de novo.';
      default:
        return sessionErrorMessage(err);
    }
  }
}
