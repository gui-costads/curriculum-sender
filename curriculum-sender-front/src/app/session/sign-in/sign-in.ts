import { Component, ElementRef, afterNextRender, computed, inject, signal } from '@angular/core';
import { FormField, form, required, submit } from '@angular/forms/signals';
import { FieldErrors } from '../../shared/field-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { RecoveryCodes } from '../recovery-codes/recovery-codes';
import { SecondFactor } from '../second-factor/second-factor';
import { Session } from '../session';
import { sessionErrorMessage } from '../session-errors';

/**
 * E-mail and password, then the code, then (the first time) the recovery
 * codes. The shell shows it in place of the page when nobody
 * is signed in, and over the page when a session ends; it never navigates,
 * so whoever signs in stays at the address they opened.
 */
@Component({
  selector: 'app-sign-in',
  imports: [FormField, FieldErrors, PageHeader, ProblemBox, RecoveryCodes, SecondFactor],
  templateUrl: './sign-in.html',
  styleUrl: '../session-form.css',
})
export class SignIn {
  private readonly session = inject(Session);

  private readonly model = signal({ email: this.session.email() ?? '', password: '' });
  protected readonly signInForm = form(this.model, (f) => {
    required(f.email, { message: 'Informe o e-mail.' });
    required(f.password, { message: 'Informe a senha.' });
  });

  protected readonly step = this.session.step;
  protected readonly title = computed(() => {
    const step = this.step();
    if (step?.kind === 'codes') {
      return 'Códigos de recuperação';
    }
    return step?.setup ? 'Ativar o segundo fator' : 'Entrar';
  });
  protected readonly locked = this.session.state() === 'locked';
  protected readonly sending = signal(false);
  protected readonly problem = signal<string | null>(null);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    afterNextRender(() =>
      host
        .querySelector<HTMLInputElement>(
          this.model().email ? '#account-password' : '#account-email',
        )
        ?.focus(),
    );
  }

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    if (this.sending()) {
      return; // a second click would count as one more attempt
    }
    await submit(this.signInForm, async () => {
      const { email, password } = this.model();
      await this.ask(() => this.session.signIn(email, password));
      this.signInForm.password().reset(''); // right or wrong, it is not needed any more
      return undefined;
    });
  }

  protected enterCode(code: string): Promise<void> {
    return this.ask(() => this.session.enterCode(code));
  }

  protected finish(): void {
    this.session.finish();
  }

  protected startAgain(): void {
    this.problem.set(null);
    this.step.set(null);
  }

  private async ask(request: () => Promise<void>): Promise<void> {
    this.problem.set(null);
    this.sending.set(true);
    try {
      await request();
    } catch (err) {
      this.problem.set(sessionErrorMessage(err));
    } finally {
      this.sending.set(false);
    }
  }
}
