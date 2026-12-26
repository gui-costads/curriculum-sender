import { Component, ElementRef, afterNextRender, inject, signal } from '@angular/core';
import { FormField, form, required, submit } from '@angular/forms/signals';
import { FieldErrors } from '../../shared/field-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { Session } from '../session';
import { sessionErrorMessage } from '../session-errors';

/**
 * E-mail and password. The shell shows it in place of the page when nobody
 * is signed in, and over the page when a session ends; it never navigates,
 * so whoever signs in stays at the address they opened.
 */
@Component({
  selector: 'app-sign-in',
  imports: [FormField, FieldErrors, PageHeader, ProblemBox],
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
    this.problem.set(null);
    await submit(this.signInForm, async () => {
      this.sending.set(true);
      try {
        const { email, password } = this.model();
        await this.session.signIn(email, password);
      } catch (err) {
        this.problem.set(sessionErrorMessage(err));
        this.signInForm.password().reset('');
      } finally {
        this.sending.set(false);
      }
      return undefined;
    });
  }
}
