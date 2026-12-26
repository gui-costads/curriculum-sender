import { Component, afterNextRender, inject, signal } from '@angular/core';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { FieldErrors } from '../../shared/field-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { Session } from '../session';
import { sessionErrorMessage } from '../session-errors';

/** Same limit as the API (account.CheckPassword), in characters, not bytes. */
const MIN_PASSWORD = 12;

/**
 * Where an invitation link leads (/convite#CODE): shows who is invited,
 * takes a password and creates the account. The code comes after the "#",
 * which browsers never send to a server, and leaves the address at once, so
 * it stays out of the history, screenshots and shared links.
 */
@Component({
  selector: 'app-invitation',
  imports: [FormField, FieldErrors, PageHeader, ProblemBox],
  templateUrl: './invitation.html',
  styleUrl: '../session-form.css',
})
export class Invitation {
  private readonly api = inject(ApiService);
  private readonly session = inject(Session);
  private readonly router = inject(Router);

  private readonly token = inject(ActivatedRoute).snapshot.fragment ?? '';
  protected readonly email = signal<string | null>(null);

  private readonly model = signal({ password: '', repeated: '' });
  // Written twice: a typo here would lock the person out of the new account.
  protected readonly passwordForm = form(this.model, (f) => {
    required(f.password, { message: 'Escolha uma senha.' });
    validate(f.password, ({ value }) =>
      value() && [...value()].length < MIN_PASSWORD
        ? { kind: 'short', message: `A senha precisa ter pelo menos ${MIN_PASSWORD} caracteres.` }
        : undefined,
    );
    validate(f.repeated, ({ value, valueOf }) =>
      value() !== valueOf(f.password)
        ? { kind: 'different', message: 'As duas senhas não são iguais.' }
        : undefined,
    );
  });

  protected readonly sending = signal(false);
  protected readonly problem = signal<string | null>(null);

  constructor() {
    if (!this.token) {
      this.problem.set(
        'Falta o código do convite. Abra o link completo que você recebeu, incluindo a parte depois do #.',
      );
      return;
    }
    // Through the router, which would otherwise keep the full address and
    // could put it back. Afterwards: this navigation is still finishing.
    afterNextRender(() => void this.router.navigateByUrl('/convite', { replaceUrl: true }));
    this.api.getInvitedEmail(this.token).subscribe({
      next: (email) => this.email.set(email),
      error: (err: unknown) => this.problem.set(sessionErrorMessage(err)),
    });
  }

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    const email = this.email();
    if (this.sending() || email === null) {
      return;
    }
    this.problem.set(null);
    await submit(this.passwordForm, async () => {
      this.sending.set(true);
      try {
        const { password } = this.model();
        await firstValueFrom(this.api.acceptInvitation(this.token, password));
        // The account exists from here on. If signing in fails, the app
        // itself shows the sign-in screen.
        await this.session.signIn(email, password).catch(() => undefined);
        await this.router.navigateByUrl('/vagas');
      } catch (err) {
        this.problem.set(sessionErrorMessage(err));
      } finally {
        this.sending.set(false);
      }
      return undefined;
    });
  }
}
