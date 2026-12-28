import {
  Component,
  ElementRef,
  afterNextRender,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { FormField, form, required, submit } from '@angular/forms/signals';
import { SecondFactorSetup } from '../../api/api.models';
import { FieldErrors } from '../../shared/field-errors';

/**
 * The code of the authenticator app, and, the first time, what to put in the
 * app. It only shows and tells: whoever uses it calls the API.
 */
@Component({
  selector: 'app-second-factor',
  imports: [FormField, FieldErrors],
  templateUrl: './second-factor.html',
  styleUrls: ['../session-form.css', './second-factor.css'],
})
export class SecondFactor {
  readonly setup = input<SecondFactorSetup>();
  /** The button, when it is not part of signing in. */
  readonly action = input<string>();
  readonly sending = input.required<boolean>();
  readonly entered = output<string>();

  private readonly model = signal({ code: '' });
  protected readonly codeForm = form(this.model, (f) =>
    required(f.code, { message: 'Digite o código.' }),
  );

  /** In groups of four: easier to copy by eye. */
  protected readonly key = computed(() =>
    this.setup()
      ?.key.match(/.{1,4}/g)
      ?.join(' '),
  );
  // Readers need a white border four squares wide around the code.
  protected readonly viewBox = computed(() => {
    const side = (this.setup()?.qr.size ?? 0) + 8;
    return `-4 -4 ${side} ${side}`;
  });

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    // On setup the field is at the end: focusing it would scroll past the steps.
    afterNextRender(() => {
      if (!this.setup()) {
        host.querySelector<HTMLInputElement>('#account-code')?.focus();
      }
    });
  }

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    if (this.sending()) {
      return; // a second click would count as one more attempt
    }
    await submit(this.codeForm, async () => {
      this.entered.emit(this.model().code);
      this.codeForm.code().reset('');
      return undefined;
    });
  }
}
