import { Component, input, output, signal } from '@angular/core';
import { FormField, form, required, submit } from '@angular/forms/signals';
import { FieldErrors } from '../shared/field-errors';

export interface Confirmation {
  password: string;
  code: string;
}

/** Asks again for the password and the code before a sensitive change. */
@Component({
  selector: 'app-confirm-form',
  imports: [FormField, FieldErrors],
  styleUrl: '../session/session-form.css',
  template: `
    <form novalidate (submit)="send($event)">
      <div class="field">
        <label for="confirm-password">Sua senha</label>
        <input
          id="confirm-password"
          type="password"
          autocomplete="current-password"
          [formField]="confirmForm.password"
        />
        <app-field-errors [field]="confirmForm.password" />
      </div>
      <div class="field">
        <label for="confirm-code">Código do aplicativo</label>
        <input
          id="confirm-code"
          type="text"
          autocomplete="one-time-code"
          spellcheck="false"
          [formField]="confirmForm.code"
        />
        <app-field-errors [field]="confirmForm.code" />
        <p class="hint">
          Se você acabou de entrar, espere o próximo código. Um código de recuperação também serve.
        </p>
      </div>
      <div class="row">
        <button type="submit" class="btn btn-primary" [disabled]="sending()">{{ action() }}</button>
        <button type="button" class="btn-quiet" (click)="cancelled.emit()">Cancelar</button>
        @if (sending()) {
          <p role="status" class="working">Conferindo…</p>
        }
      </div>
    </form>
  `,
})
export class ConfirmForm {
  readonly action = input.required<string>();
  readonly sending = input.required<boolean>();
  readonly confirmed = output<Confirmation>();
  readonly cancelled = output<void>();

  private readonly model = signal<Confirmation>({ password: '', code: '' });
  protected readonly confirmForm = form(this.model, (f) => {
    required(f.password, { message: 'Digite a senha.' });
    required(f.code, { message: 'Digite o código.' });
  });

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    if (this.sending()) {
      return; // a second click would count as one more attempt
    }
    await submit(this.confirmForm, async () => {
      this.confirmed.emit(this.model());
      this.confirmForm().reset({ password: '', code: '' }); // no secret stays on the screen
      return undefined;
    });
  }
}
